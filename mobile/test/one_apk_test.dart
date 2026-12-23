import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

// D-195 "One APK for every customer": every install has a Let's Encrypt
// certificate, so the app trusts the system CAs only and bundles none.
void main() {
  test('the APK bundles no private CA', () {
    expect(File('pubspec.yaml').readAsStringSync(), isNot(contains('assets/certs')));
    expect(Directory('assets/certs').existsSync(), isFalse);
  });
}
