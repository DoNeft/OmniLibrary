import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:omnilibrary/core/api/api_client.dart';
import 'package:omnilibrary/core/api/fingerprint.dart';

// `openssl x509 -pubkey | openssl pkey -pubin -outform DER | openssl dgst -sha256`
// of test/fixtures/cert.pem, written with colons.
const _fixtureFingerprint =
    'A1:01:A7:A0:D2:75:4A:AC:51:67:A3:CF:13:35:20:EC:38:ED:75:9B:0C:C2:AB:F3:86:E4:C8:67:26:2E:B2:EB';

void main() {
  late HttpServer server;
  late Uri origin;
  late List<HttpRequest> seen;

  setUp(() async {
    final context = SecurityContext()
      ..useCertificateChain('test/fixtures/cert.pem')
      ..usePrivateKey('test/fixtures/key.pem');
    server = await HttpServer.bindSecure('127.0.0.1', 0, context);
    origin = Uri(scheme: 'https', host: '127.0.0.1', port: server.port);
    seen = [];
    server.listen((request) async {
      seen.add(request);
      if (request.uri.path == '/denied') {
        request.response
          ..statusCode = 401
          ..write(jsonEncode({'error': {'code': 'unauthenticated', 'message': 'x'}}));
      } else {
        request.response.write(jsonEncode({'ok': true}));
      }
      await request.response.close();
    });
  });

  tearDown(() => server.close(force: true));

  test('reads the fingerprint the way the server writes it', () {
    final der = _pemToDer(File('test/fixtures/cert.pem').readAsStringSync());
    expect(certFingerprint(der), _fixtureFingerprint);
  });

  test('a pinned client accepts the pinned certificate and sends the token as a header', () async {
    final client = ApiClient(origin, fingerprint: _fixtureFingerprint, token: 'secret');
    expect(await client.get('/api/v1/info'), {'ok': true});
    expect(seen.single.headers.value('Authorization'), 'Bearer secret');
    expect(seen.single.uri.toString(), isNot(contains('secret')));
  });

  test('a pinned client refuses another fingerprint', () async {
    final other = _fixtureFingerprint.replaceFirst('A1', 'B1');
    final client = ApiClient(origin, fingerprint: other);
    await expectLater(
      client.get('/api/v1/info'),
      throwsA(isA<ApiException>().having((e) => e.kind, 'kind', ApiFailure.certificate)),
    );
    expect(seen, isEmpty, reason: 'nothing may reach the server');
  });

  test('a client without a pin refuses a self-signed certificate', () async {
    final client = ApiClient(origin);
    await expectLater(
      client.get('/api/v1/info'),
      throwsA(isA<ApiException>().having((e) => e.kind, 'kind', ApiFailure.certificate)),
    );
  });

  test('the presented fingerprint of a self-signed server is read without sending a request', () async {
    expect(await presentedFingerprint(origin), _fixtureFingerprint);
    expect(seen, isEmpty);
  });

  test('an error answer gives its status and code', () async {
    final client = ApiClient(origin, fingerprint: _fixtureFingerprint);
    await expectLater(
      client.get('/denied'),
      throwsA(isA<ApiException>()
          .having((e) => e.status, 'status', 401)
          .having((e) => e.code, 'code', 'unauthenticated')),
    );
  });

  test('a closed port is a network failure', () async {
    final port = server.port;
    await server.close(force: true);
    final client = ApiClient(Uri(scheme: 'https', host: '127.0.0.1', port: port));
    await expectLater(
      client.get('/api/v1/info'),
      throwsA(isA<ApiException>().having((e) => e.kind, 'kind', ApiFailure.network)),
    );
  });

  group('parseServerAddress', () {
    const cases = {
      'nas.local:8080': 'https://nas.local:8080',
      ' https://photos.example.org ': 'https://photos.example.org',
      'https://photos.example.org/library?x=1': 'https://photos.example.org',
      'http://nas.local': null,
      '': null,
      'https://': null,
    };
    cases.forEach((input, want) {
      test('"$input"', () => expect(parseServerAddress(input)?.toString(), want));
    });
  });
}

Uint8List _pemToDer(String pem) => base64.decode(
      const LineSplitter().convert(pem).where((l) => !l.startsWith('-----')).join(),
    );
