import 'package:flutter_test/flutter_test.dart';

import '../tool/check_wire_bodies.dart';

// The CI gate itself (tool/check_wire_bodies.dart, TAQ-94).
void main() {
  test('flags a map literal body, also lines below the call', () {
    const src = '''
void f() {
  outbox.enqueue(OutboxOp(
    id: id,
    path: '/x/(y',
    body: <String, dynamic>{'x': 1},
  ));
  api.post('/a', body: const {'b': 2});
  _api.put('/p', body: {'x': 1});
}
''';
    expect(violations('lib/a.dart', src),
        [startsWith('lib/a.dart:5: '), startsWith('lib/a.dart:7: '), startsWith('lib/a.dart:8: ')]);
  });

  test('passes typed bodies, non-request `body:` and the allowlist', () {
    const src = '''
void f() {
  outbox.enqueue(OutboxOp(kind: 'scan', body: ScanBody(id: id).toJson()));
  _api.send(op.method, op.path, body: op.body);
  Scaffold(body: Center(child: x));
  outbox.enqueue(OutboxOp(kind: 'sos_ack', body: const {}));
}
''';
    expect(violations('lib/features/field_actions.dart', src), isEmpty);
    expect(violations('lib/other.dart', src), hasLength(1), reason: 'sos_ack is allowed in field_actions.dart only');
  });
}
