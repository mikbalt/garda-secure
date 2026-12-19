import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:securepatrol/core/services/health.dart';
import 'package:securepatrol/shared/models/wire.g.dart';

import 'support/fake_api.dart';
import 'support/harness.dart';

void main() {
  late Harness h;

  setUp(() async => h = await Harness.create(api: FakeApi()));
  tearDown(() async => h.dispose());

  const guardA = '00000000-0000-4000-8000-0000000000a1';
  const guardB = '00000000-0000-4000-8000-0000000000b2';

  HealthBeacon beacon() {
    final log = ErrorLog(h.db);
    for (var i = 0; i < 11; i++) {
      log.entries.add({'at': '2026-01-02T03:04:05.000Z', 'src': 'zone', 'error': 'Test error $i', 'stack': '#0 test'});
    }
    // An entry from before ErrorLog cut its text to 300 characters.
    log.entries.add({'at': '2026-01-02T03:04:06.000Z', 'src': 'push', 'error': 'x' * 700});
    return HealthBeacon(
      api: h.api,
      errors: log,
      active: () => true,
      snapshot: () => const HealthSnapshot(
        outboxPending: 3,
        outboxFailed: 1,
        outboxPaused: 'device_revoked',
        sosPending: 2,
        pinFailures: {guardA: 2, guardB: 3},
        dbKeyReset: true,
      ),
    );
  }

  test('payload converts the device state into the documented beacon (D-144)', () {
    final json = beacon().payload().toJson();
    expect(json['outbox_paused'], isTrue);
    expect(json['sos_pending'], 2);
    expect(json['pin_failures'], 5);
    expect(json['db_key_reset'], isTrue);
    final errors = json['errors'] as List<String>;
    expect(errors, hasLength(10));
    expect(errors.first, 'Test error 2', reason: 'the last 10 entries');
    expect(errors.every((e) => e.length <= 500), isTrue);
    expect(errors.last, 'x' * 500);
    expect(json.containsKey('push'), isFalse);
    expect(json.containsKey('last_sync'), isFalse, reason: 'null timestamps are left out');
    final text = jsonEncode(json);
    expect(text, isNot(contains(guardA)));
    expect(text, isNot(contains(guardB)));
    expect(text, isNot(contains('#0 test')), reason: 'stacks stay on the device');

    expect(TelemetryBody.fromJson(json).toJson(), equals(json));
  });

  test('send posts the typed payload', () async {
    final b = beacon();
    await b.send();
    final call = h.api.calls.single;
    expect(call.path, HealthBeacon.path);
    // Exactly the typed payload: nothing is added on the way out (sent_at is the clock).
    expect(call.json..remove('sent_at'), equals(b.payload().toJson()..remove('sent_at')));
  });
}
