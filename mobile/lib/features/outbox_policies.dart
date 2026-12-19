import '../core/api/api_client.dart';
import '../core/database/sync_service.dart';

/// The outbox kinds the field actions queue, each with how the outbox
/// retries it (TAQ-95). A kind missing here cannot be enqueued.
const fieldOutboxPolicies = <String, OutboxPolicy>{
  'clock_in': _ClockIn(),
  'clock_out': _ClockOut(),
  'session_start': OutboxPolicy(),
  'scan': OutboxPolicy(),
  'session_end': _Replay('session_ended'),
  'incident': OutboxPolicy(),
  'defect': OutboxPolicy(),
  'visitor': OutboxPolicy(),
  'visitor_exit': _Replay('already_exited'),
  'sos': _Sos(),
  'sos_ack': _Replay('already_acknowledged'),
};

/// The server answers a replay with [code] once the first attempt applied.
class _Replay extends OutboxPolicy {
  const _Replay(this.code);

  final String code;

  @override
  Future<bool> alreadyDone(OutboxOp op, ApiException e, Outbox outbox) async => e.code == code;
}

class _ClockIn extends OutboxPolicy {
  const _ClockIn();

  @override
  Future<bool> alreadyDone(OutboxOp op, ApiException e, Outbox outbox) async {
    if (e.code != 'already_clocked_in') return false;
    // The guard is clocked in (earlier attempt or another tablet). Later
    // clock-outs must close the server's record, not our client ID.
    final attendanceId = op.body['id'];
    for (final o in await outbox.list()) {
      if (o.kind == 'clock_out' && o.guardId == op.guardId && o.body['attendance_id'] == attendanceId) {
        await outbox.replaceBody(o.id, Map<String, dynamic>.of(o.body)..remove('attendance_id'));
      }
    }
    return true;
  }
}

class _ClockOut extends OutboxPolicy {
  const _ClockOut();

  @override
  Future<bool> alreadyDone(OutboxOp op, ApiException e, Outbox outbox) async {
    if (e.code != 'not_clocked_in') return false;
    // Unless our own clock-in never made it (then the guard must see it).
    final ops = await outbox.list();
    return !ops.any((o) => o.kind == 'clock_in' && o.guardId == op.guardId && o.status == 'failed');
  }
}

/// An SOS is never parked and retries every 10 seconds.
class _Sos extends OutboxPolicy {
  const _Sos();

  @override
  Duration backoff(int attempts) => const Duration(seconds: 10);

  @override
  bool get neverPark => true;

  @override
  Map<String, dynamic>? repairRejected(OutboxOp op, ApiException e) {
    // A skewed device clock is the likely cause: drop the client time and let
    // the server stamp it.
    if (e.code != 'timestamp_out_of_range') return null;
    final body = Map<String, dynamic>.of(op.body);
    return body.remove('fired_at') != null ? body : null;
  }
}
