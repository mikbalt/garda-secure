import 'package:flutter_test/flutter_test.dart';
import 'package:securepatrol/core/api/tls.dart';
import 'package:securepatrol/core/auth/pairing.dart';
import 'package:securepatrol/core/storage/secure_store.dart';

/// TAQ-157 (D-194, D-195): the tablet pairs by scanning https://<host>/pair/<code>.
void main() {
  group('PairLink.parse', () {
    test('reads the QR and the typed address', () {
      for (final input in [
        'https://garda.example.co.id/pair/ABCDE-FGH01',
        'garda.example.co.id/pair/abcde-fgh01',
        '  https://garda.example.co.id/pair/ABCDEFGHOL  ',
      ]) {
        final l = PairLink.parse(input, preset: '');
        expect(l?.server, 'https://garda.example.co.id', reason: input);
        expect(l?.code, 'ABCDEFGH01', reason: input);
      }
      expect(PairLink.parse('https://garda.example.co.id:8443/pair/ABCDE-FGH01', preset: '')?.server, 'https://garda.example.co.id:8443');
    });

    test('a bare code needs a preset server', () {
      expect(PairLink.parse('ABCDE-FGH01', preset: ''), isNull);
      expect(PairLink.parse('ABCDE-FGH01', preset: 'https://garda.example.co.id')?.server, 'https://garda.example.co.id');
    });

    test('rejects anything that is not a pair link', () {
      for (final bad in [
        '',
        'SP1.checkpoint-qr.signature', // a patrol checkpoint sticker
        'https://garda.example.co.id/pair/ABCDE-FGHU1', // U is not Crockford
        'https://garda.example.co.id/pair/ABCDE-FGH0',
        'https://garda.example.co.id/other/ABCDE-FGH01',
        'https://garda.example.co.id/pair/ABCDE-FGH01/x',
        'https://user@garda.example.co.id/pair/ABCDE-FGH01',
        'https://garda.example.co.id/pair/ABCDE-FGH01?next=evil',
        'ftp://garda.example.co.id/pair/ABCDE-FGH01',
      ]) {
        expect(PairLink.parse(bad, preset: ''), isNull, reason: bad);
      }
    });
  });

  group('PairClient', () {
    const link = PairLink('https://garda.example.co.id', 'ABCDEFGH01');
    late MemorySecureStore store;
    late List<Map<String, dynamic>> sent;
    PairClient client((int, Object?) answer) => PairClient(store, post: (url, body) async {
          expect(url, 'https://garda.example.co.id/api/v1/pair/redeem');
          sent.add(body);
          return answer;
        });
    setUp(() {
      store = MemorySecureStore();
      sent = [];
      TrustStore.allowHttp = false; // as in a release build
    });

    test('sends one install id per install, never the label unchecked', () async {
      final c = client((202, {'state': 'awaiting_approval'}));
      expect(await c.redeem(link, 'Samsung SM-T220'), isA<PairWaiting>());
      expect(await c.redeem(link, '${'x' * 70}\n'), isA<PairWaiting>());
      expect(sent[0]['install_id'], matches(RegExp(r'^[0-9a-f]{32}$')));
      expect(sent[1]['install_id'], sent[0]['install_id']);
      expect(sent[0], containsPair('client', 'tablet'));
      expect(sent[0], containsPair('code', 'ABCDEFGH01'));
      expect((sent[1]['label'] as String).length, lessThanOrEqualTo(60));
      expect(sent[1]['label'], isNot(contains('\n')));
    });

    test('an approved redeem yields the server config and the offline token', () async {
      final out = await client((200, {
        'kind': 'tablet', 'device_id': 'd-1', 'realm': 'securepatrol-client1', 'client_id': 'securepatrol-tablet',
        'token_endpoint': 'https://garda.example.co.id/auth/realms/securepatrol-client1/protocol/openid-connect/token',
        'refresh_token': 'rt-1', 'site': {'id': 's-1', 'name': 'Gudang Cikarang'},
      })).redeem(link, 'Tab');
      expect(out, isA<PairEnrolled>());
      final e = out as PairEnrolled;
      expect(e.config.serverUrl, 'https://garda.example.co.id');
      expect(e.config.realm, 'securepatrol-client1');
      expect(e.config.clientId, 'securepatrol-tablet');
      expect(e.config.tokenEndpoint, 'https://garda.example.co.id/auth/realms/securepatrol-client1/protocol/openid-connect/token');
      expect(e.refreshToken, 'rt-1');
      expect(e.siteName, 'Gudang Cikarang');
    });

    test('a credential that does not fit is refused', () async {
      for (final body in <Map<String, dynamic>>[
        {'kind': 'tablet', 'realm': 'r', 'client_id': 'c', 'token_endpoint': 'http://x/auth/realms/r/protocol/openid-connect/token', 'refresh_token': 't'},
        {'kind': 'tablet', 'realm': 'r', 'client_id': 'c', 'token_endpoint': 'https://x/auth/realms/other/protocol/openid-connect/token', 'refresh_token': 't'},
        {'kind': 'tablet', 'realm': 'r/../x', 'client_id': 'c', 'token_endpoint': 'https://x/auth/realms/r/../x/protocol/openid-connect/token', 'refresh_token': 't'},
        {'kind': 'tablet', 'realm': 'r', 'client_id': 'c', 'token_endpoint': 'https://x/auth/realms/r/protocol/openid-connect/token', 'refresh_token': ''},
        {'kind': 'phone', 'realm': 'r'},
      ]) {
        final out = await client((200, body)).redeem(link, 'Tab');
        expect(out, isA<PairFailed>(), reason: '$body');
        expect((out as PairFailed).reason, 'server');
      }
    });

    test('terminal answers end the wait; the rest keep it going', () async {
      for (final (status, code) in [
        (410, 'pair_code_expired'),
        (409, 'pair_code_used'),
        (403, 'pair_denied'),
        (410, 'pair_approval_expired'),
        (404, 'pair_code_invalid'),
      ]) {
        final out = await client((status, {'code': code})).redeem(link, 'Tab');
        expect(out, isA<PairFailed>(), reason: code);
        expect((out as PairFailed).reason, code);
      }
      expect(await client((503, {'code': 'kc_unavailable'})).redeem(link, 'Tab'), isA<PairWaiting>());
      expect(await client((429, {'code': 'rate_limited'})).redeem(link, 'Tab'), isA<PairWaiting>());
    });
  });
}
