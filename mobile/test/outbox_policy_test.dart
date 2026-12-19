import 'package:connectivity_plus/connectivity_plus.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:securepatrol/core/api/api_client.dart';
import 'package:securepatrol/core/database/local_db.dart';
import 'package:securepatrol/core/database/sync_service.dart';
import 'package:securepatrol/features/outbox_policies.dart';
import 'package:sqflite_common_ffi/sqflite_ffi.dart';

import 'support/fake_api.dart';

/// A made-up kind exercising every policy hook.
class _FakePolicy extends OutboxPolicy {
  const _FakePolicy();

  @override
  Duration backoff(int attempts) => Duration(seconds: 40 + attempts);

  @override
  bool get neverPark => true;

  @override
  Map<String, dynamic>? repairRejected(OutboxOp op, ApiException e) => e.code == 'fixable' ? {'fixed': true} : null;

  @override
  Future<bool> alreadyDone(OutboxOp op, ApiException e, Outbox outbox) async => e.code == 'fake_done';
}

ApiException err(int status, String code) => ApiException(status: status, code: code, message: code);

const kinds = ['clock_in', 'clock_out', 'session_start', 'scan', 'session_end', 'incident', 'defect', 'visitor', 'visitor_exit', 'sos', 'sos_ack'];

/// The replay code each kind treats as "already done".
const replayCode = {
  'clock_in': 'already_clocked_in',
  'clock_out': 'not_clocked_in',
  'session_end': 'session_ended',
  'sos_ack': 'already_acknowledged',
  'visitor_exit': 'already_exited',
};

/// Retry schedule in seconds after the 1st..8th failure.
List<int> scheduleOf(String kind) => kind == 'sos' ? List.filled(8, 10) : const [5, 15, 30, 60, 120, 300, 600, 600];

void main() {
  late LocalDb db;
  setUp(() async {
    sqfliteFfiInit();
    db = await LocalDb.open(factory: databaseFactoryFfi, path: inMemoryDatabasePath);
  });
  tearDown(() => db.db.close());

  Outbox outboxWith(FakeApi api, {int maxAttempts = 50}) => Outbox(
        db,
        api,
        policies: fieldOutboxPolicies,
        connectivity: const Stream<List<ConnectivityResult>>.empty(),
        tick: const Duration(hours: 1),
        maxAttempts: maxAttempts,
      );

  OutboxOp op(String kind, {Map<String, dynamic>? body, DateTime? createdAt}) => OutboxOp(
        id: 'x-$kind',
        kind: kind,
        method: 'POST',
        path: '/$kind',
        guardId: 'g-1',
        priority: kind == 'sos' || kind == 'sos_ack' ? 0 : 1,
        body: body ?? {'id': 'x-$kind'},
        createdAt: createdAt,
      );

  Future<OutboxOp?> item(Outbox o) async {
    final l = await o.list();
    return l.isEmpty ? null : l.single;
  }

  group('a registered policy drives the outbox', () {
    Outbox fakeOutbox(FakeApi api) => Outbox(db, api,
        policies: const {'fake': _FakePolicy()}, connectivity: const Stream<List<ConnectivityResult>>.empty(), tick: const Duration(hours: 1), maxAttempts: 2);

    test('an unregistered kind cannot be enqueued', () async {
      final o = fakeOutbox(FakeApi());
      await expectLater(o.enqueue(op('scan'), send: false), throwsArgumentError);
      expect(await o.list(), isEmpty);
      o.dispose();
    });

    test('backoff and never-park', () async {
      final api = FakeApi(handler: (c) async => throw err(503, 'unavailable'));
      final o = fakeOutbox(api);
      await o.enqueue(op('fake'), send: false);
      for (var i = 0; i < 3; i++) {
        await o.flush();
      }
      final it = (await item(o))!;
      expect(it.status, 'pending', reason: 'past maxAttempts but never parked');
      expect(it.nextAt.difference(DateTime.now().toUtc()).inSeconds, inInclusiveRange(41, 43));
      expect(o.sosPending, isTrue);
      o.dispose();
    });

    test('a rejection is repaired and resent, or kept and flagged', () async {
      final api = FakeApi(script: [err(400, 'fixable'), err(400, 'nope')]);
      final o = fakeOutbox(api);
      await o.enqueue(op('fake'), send: false);
      await o.process();
      expect(api.calls.map((c) => c.json), [{'id': 'x-fake'}, {'fixed': true}]);
      final it = (await item(o))!;
      expect(it.status, 'pending');
      expect(o.sosRejected, isTrue);
      o.dispose();
    });

    test('already done', () async {
      final o = fakeOutbox(FakeApi(script: [err(409, 'fake_done')]));
      await o.enqueue(op('fake'), send: false);
      await o.process();
      expect(await item(o), isNull);
      o.dispose();
    });
  });

  // Preserve test (TAQ-95): observable per-kind retry behaviour, written
  // against the code before OutboxPolicy existed.
  group('every existing kind keeps its retry behaviour', () {
    for (final kind in kinds) {
      final neverPark = kind == 'sos';

      test('$kind: backoff schedule', () async {
        final api = FakeApi(handler: (c) async => throw err(503, 'unavailable'));
        final o = outboxWith(api);
        await o.enqueue(op(kind), send: false);
        final waits = <int>[];
        for (var i = 0; i < 8; i++) {
          final before = DateTime.now().toUtc();
          await o.flush();
          waits.add((await item(o))!.nextAt.difference(before).inMilliseconds);
        }
        final want = scheduleOf(kind);
        for (var i = 0; i < 8; i++) {
          expect(waits[i], inInclusiveRange(want[i] * 1000 - 1000, want[i] * 1000 + 2000), reason: 'after failure ${i + 1}');
        }
        o.dispose();
      });

      test('$kind: attempt cap', () async {
        final api = FakeApi(handler: (c) async => throw err(500, 'internal'));
        final o = outboxWith(api, maxAttempts: 3);
        await o.enqueue(op(kind), send: false);
        for (var i = 0; i < 2; i++) {
          await o.flush();
        }
        expect((await item(o))!.status, 'pending');
        await o.flush();
        final it = (await item(o))!;
        expect(it.status, neverPark ? 'pending' : 'failed');
        if (!neverPark) expect(it.lastCode, 'retry_limit');
        o.dispose();
      });

      test('$kind: max age (3 days, after 10 attempts)', () async {
        final api = FakeApi(handler: (c) async => throw err(500, 'internal'));
        final o = outboxWith(api);
        await o.enqueue(op(kind, createdAt: DateTime.now().toUtc().subtract(const Duration(days: 4))), send: false);
        await db.db.update('outbox', {'attempts': 9});
        await o.flush();
        expect((await item(o))!.status, 'pending', reason: 'old but only 9 attempts before this one');
        await o.flush();
        expect((await item(o))!.status, neverPark ? 'pending' : 'failed');

        await o.discard('x-$kind');
        await o.enqueue(op(kind, createdAt: DateTime.now().toUtc().subtract(const Duration(days: 2))), send: false);
        await db.db.update('outbox', {'attempts': 20});
        await o.flush();
        expect((await item(o))!.status, 'pending', reason: 'young enough');
        o.dispose();
      });

      test('$kind: network errors never park', () async {
        final api = FakeApi(handler: (c) async => throw const ApiException(network: true, message: 'offline'));
        final o = outboxWith(api, maxAttempts: 2);
        await o.enqueue(op(kind), send: false);
        for (var i = 0; i < 4; i++) {
          await o.flush();
        }
        final it = (await item(o))!;
        expect(it.status, 'pending');
        expect(it.lastCode, 'network');
        o.dispose();
      });

      test('$kind: rejection', () async {
        final api = FakeApi(script: [err(400, 'no_shift')]);
        final o = outboxWith(api);
        await o.enqueue(op(kind), send: false);
        final before = DateTime.now().toUtc();
        await o.process();
        final it = (await item(o))!;
        expect(it.lastCode, 'no_shift');
        expect(it.attempts, 1);
        if (neverPark) {
          expect(it.status, 'pending');
          expect(o.sosRejected, isTrue);
          expect(o.sosPending, isTrue);
          expect(it.nextAt.difference(before).inSeconds, inInclusiveRange(9, 11));
        } else {
          expect(it.status, 'failed');
          expect(o.sosRejected, isFalse);
        }
        o.dispose();
      });

      test('$kind: timestamp_out_of_range', () async {
        final api = FakeApi(script: [err(400, 'timestamp_out_of_range')]);
        final o = outboxWith(api);
        await o.enqueue(op(kind, body: {'id': 'x-$kind', 'fired_at': '2020-01-01T00:00:00Z'}), send: false);
        await o.process();
        if (neverPark) {
          expect(api.calls, hasLength(2), reason: 'resent at once');
          expect(api.calls.last.json, {'id': 'x-$kind'}, reason: 'without the client time');
          expect(await item(o), isNull);
          expect(o.sosRejected, isFalse);
        } else {
          expect(api.calls, hasLength(1));
          final it = (await item(o))!;
          expect(it.status, 'failed');
          expect(it.body, {'id': 'x-$kind', 'fired_at': '2020-01-01T00:00:00Z'});
        }
        o.dispose();
      });

      test('$kind: device denial', () async {
        final api = FakeApi(script: [err(403, 'device_revoked')]);
        final o = outboxWith(api);
        await o.enqueue(op(kind), send: false);
        await o.process();
        expect(o.pauseCode, 'device_revoked');
        expect((await item(o))!.attempts, 0);
        expect(o.sosRejected, neverPark);
        o.dispose();
      });

      for (final code in replayCode.values.toSet()) {
        final done = replayCode[kind] == code;
        test('$kind: replay code $code ${done ? 'is success' : 'is not'}', () async {
          final api = FakeApi(script: [err(409, code)]);
          final o = outboxWith(api);
          await o.enqueue(op(kind), send: false);
          await o.process();
          final it = await item(o);
          if (done) {
            expect(it, isNull);
          } else {
            expect(it!.status, neverPark ? 'pending' : 'failed');
            expect(it.lastCode, code);
          }
          o.dispose();
        });
      }
    }
  });
}
