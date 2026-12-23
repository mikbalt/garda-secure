import 'dart:math';

import 'package:dio/dio.dart';

import '../../config/env.dart';
import '../api/tls.dart';
import '../storage/secure_store.dart';

/// A pairing link from the issuer's screen (D-194, D-195):
/// `https://<host>/pair/<CODE>`. The server is the link's origin.
class PairLink {
  const PairLink(this.server, this.code);

  /// Origin of the installation, e.g. `https://garda.example.co.id`.
  final String server;

  /// The 10 Crockford characters, normalised.
  final String code;

  static const _alphabet = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';

  /// Normalises a code like the server: case, dashes and spaces are ignored,
  /// O reads as 0 and I or L as 1. Null when it is not a pair code.
  static String? normaliseCode(String s) {
    final out = StringBuffer();
    for (final ch in s.toUpperCase().split('')) {
      if (ch == '-' || ch == ' ') continue;
      final c = switch (ch) { 'O' => '0', 'I' || 'L' => '1', _ => ch };
      if (!_alphabet.contains(c) || out.length >= 10) return null;
      out.write(c);
    }
    return out.length == 10 ? out.toString() : null;
  }

  /// Reads a scanned QR or a typed address (`host/pair/CODE`, https://
  /// optional). A bare code works only when the build presets a server.
  static PairLink? parse(String input, {String preset = ServerConfig.presetServer}) {
    final s = input.trim();
    if (!s.contains('/')) {
      final code = normaliseCode(s);
      return code == null || preset.isEmpty ? null : PairLink(ServerConfig.normalizeUrl(preset), code);
    }
    final uri = Uri.tryParse(s.contains('://') ? s : 'https://$s');
    if (uri == null || !(uri.scheme == 'https' || (uri.scheme == 'http' && TrustStore.allowHttp))) return null;
    if (uri.host.isEmpty || uri.userInfo.isNotEmpty || uri.hasQuery || uri.hasFragment) return null;
    final seg = uri.pathSegments;
    if (seg.length != 2 || seg[0] != 'pair') return null;
    final code = normaliseCode(seg[1]);
    return code == null ? null : PairLink('${uri.scheme}://${uri.authority}', code);
  }
}

/// What one redeem call tells the tablet.
sealed class PairOutcome {
  const PairOutcome();
}

/// Scanned; waiting for Setujui on the issuer's screen (or a transient
/// failure: offline, Keycloak busy, rate limited — the next poll retries).
class PairWaiting extends PairOutcome {
  const PairWaiting({this.offline = false});
  final bool offline;
}

/// Approved and collected: the server, the realm and the offline token.
class PairEnrolled extends PairOutcome {
  const PairEnrolled({required this.config, required this.refreshToken, required this.siteName});
  final ServerConfig config;
  final String refreshToken;
  final String siteName;
}

/// The pairing is over without a credential: the server's code
/// (`pair_denied`, `pair_code_used`, ...) or `server` for an answer that
/// does not fit.
class PairFailed extends PairOutcome {
  const PairFailed(this.reason);
  final String reason;
}

typedef PairPost = Future<(int, Object?)> Function(String url, Map<String, dynamic> body);

/// Calls `POST /api/v1/pair/redeem` with this install's ID (D-194).
class PairClient {
  PairClient(this._store, {PairPost? post}) : _post = post ?? _dioPost;

  final SecureStore _store;
  final PairPost _post;

  static final _dio = TrustStore.dio(BaseOptions(connectTimeout: const Duration(seconds: 10), receiveTimeout: const Duration(seconds: 20)));

  static Future<(int, Object?)> _dioPost(String url, Map<String, dynamic> body) async {
    final res = await _dio.post<Object?>(url, data: body, options: Options(validateStatus: (_) => true));
    return (res.statusCode ?? 0, res.data);
  }

  /// 128 random bits, made once per install; Android drops it on uninstall.
  Future<String> installId() async {
    final have = await _store.read(SecureKeys.installId);
    if (have != null) return have;
    final r = Random.secure();
    final id = List.generate(16, (_) => r.nextInt(256).toRadixString(16).padLeft(2, '0')).join();
    await _store.write(SecureKeys.installId, id);
    return id;
  }

  static const _terminal = {'pair_code_invalid', 'pair_code_expired', 'pair_code_used', 'pair_denied', 'pair_approval_expired', 'invalid_body'};

  Future<PairOutcome> redeem(PairLink link, String label) async {
    final url = '${link.server}/api/v1/pair/redeem';
    if (!TrustStore.isAllowed(url)) return const PairFailed('insecure');
    final (int, Object?) res;
    try {
      res = await _post(url, {'code': link.code, 'install_id': await installId(), 'client': 'tablet', 'label': cleanLabel(label)});
    } on DioException {
      return const PairWaiting(offline: true);
    }
    final (status, data) = res;
    final body = data is Map ? data.cast<String, dynamic>() : const <String, dynamic>{};
    if (status == 200) return _enrolled(link, body) ?? const PairFailed('server');
    final code = body['code'];
    if (code is String && _terminal.contains(code)) return PairFailed(code);
    if (status == 202 || status == 429 || status >= 500) return const PairWaiting();
    return const PairFailed('server');
  }

  /// The tablet's label: printable, at most 60 characters (the server checks too).
  static String cleanLabel(String s) {
    final printable = s.replaceAll(RegExp(r'[\x00-\x1f\x7f\u200e\u200f\u202a-\u202e\u2066-\u2069]'), ' ').trim();
    final out = printable.isEmpty ? 'Tablet' : printable;
    return out.length <= 60 ? out : out.substring(0, 60).trim();
  }

  static final _realm = RegExp(r'^[A-Za-z0-9._-]{1,100}$');

  /// The credential must fit the link: https, the realm in the token endpoint.
  static PairEnrolled? _enrolled(PairLink link, Map<String, dynamic> b) {
    final realm = b['realm'], client = b['client_id'], endpoint = b['token_endpoint'], token = b['refresh_token'];
    if (b['kind'] != 'tablet' || realm is! String || client is! String || endpoint is! String || token is! String) return null;
    final suffix = '/realms/$realm/protocol/openid-connect/token';
    if (!_realm.hasMatch(realm) || realm.contains('..') || client.isEmpty || token.isEmpty) return null;
    if (!endpoint.endsWith(suffix) || !TrustStore.isAllowed(endpoint)) return null;
    final site = b['site'] is Map ? (b['site'] as Map)['name'] : null;
    return PairEnrolled(
      config: ServerConfig(
        serverUrl: link.server,
        realm: realm,
        keycloakUrl: endpoint.substring(0, endpoint.length - suffix.length),
        clientId: client,
      ),
      refreshToken: token,
      siteName: site is String ? site : '',
    );
  }
}
