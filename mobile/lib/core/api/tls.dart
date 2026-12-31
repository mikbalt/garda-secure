import 'package:flutter/foundation.dart';

/// HTTPS only for every call of the app (MOB-8). Dart's `HttpClient` trusts
/// the system CAs, and every install has a Let's Encrypt certificate
/// (D-195, D-197), so nothing is bundled.
class Https {
  Https._();

  /// Plain `http://` server URLs are refused unless this is a debug build or
  /// the build sets `--dart-define=SP_ALLOW_HTTP=true` (lab use only).
  static bool allowHttp = kDebugMode || const bool.fromEnvironment('SP_ALLOW_HTTP');

  /// Rejects cleartext URLs (the device token and guard PINs travel there).
  static void checkUrl(String url) {
    if (url.startsWith('https://')) return;
    if (url.startsWith('http://') && allowHttp) return;
    throw const InsecureUrl();
  }

  static bool isAllowed(String url) {
    try {
      checkUrl(url);
      return true;
    } on InsecureUrl {
      return false;
    }
  }
}

class InsecureUrl implements Exception {
  const InsecureUrl();
  @override
  String toString() => 'https is required';
}
