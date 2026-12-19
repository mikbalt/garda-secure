// Consumer half of the JSON contract (TAQ-94): every golden the Go side pins in
// testdata/api_contracts must survive fromJson -> toJson in the generated
// classes unchanged. The producer half is backend/internal/wire/golden_test.go.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:securepatrol/shared/models/wire.g.dart';

void main() {
  // flutter test runs with mobile/ as the working directory.
  final goldens = Directory('../testdata/api_contracts').listSync().whereType<File>().where((f) => f.path.endsWith('.json')).toList()
    ..sort((a, b) => a.path.compareTo(b.path));
  String stem(File f) => f.uri.pathSegments.last.replaceFirst(RegExp(r'(\.min)?\.json$'), '');

  test('goldens are present', () => expect(goldens, isNotEmpty));

  for (final f in goldens) {
    test('${f.uri.pathSegments.last} round-trips', () {
      final decode = wireDecoders[stem(f)];
      expect(decode, isNotNull, reason: 'no generated class ${stem(f)}; run `go run ./cmd/apigen` in backend/');
      final golden = jsonDecode(f.readAsStringSync()) as Map<String, dynamic>;
      expect(decode!(golden).toJson(), equals(golden));
    });
  }

  test('every generated body has a golden', () {
    final stems = goldens.map(stem).toSet();
    for (final name in wireDecoders.keys) {
      expect(stems, contains(name), reason: 'add samples for $name in backend/internal/wire/golden_test.go and run it with -update');
    }
  });
}
