import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'fingerprint.dart';

enum ApiFailure { network, certificate, http }

/// A failed call. It carries the status and the server's error code, never
/// the token, the address of a request or a response body.
class ApiException implements Exception {
  const ApiException(this.kind, {this.status, this.code});

  final ApiFailure kind;
  final int? status;
  final String? code;

  @override
  String toString() => 'ApiException($kind, status: $status, code: $code)';
}

/// Turns what a person typed into the origin of a server, or null.
/// The scheme defaults to https and plain http is refused: the server only
/// speaks TLS.
Uri? parseServerAddress(String input) {
  var text = input.trim();
  if (text.isEmpty) return null;
  if (!text.contains('://')) text = 'https://$text';
  final uri = Uri.tryParse(text);
  if (uri == null || uri.scheme != 'https' || uri.host.isEmpty) return null;
  return Uri(scheme: 'https', host: uri.host, port: uri.hasPort ? uri.port : null);
}

/// The fingerprint of the certificate a server presents, or null when the
/// system already trusts it (a public certificate, nothing to pin).
///
/// For a certificate the system rejects, the handshake is accepted only to
/// read the certificate, and the socket is closed before any byte is sent:
/// the person then confirms the fingerprint, and every later request goes
/// through [ApiClient], which refuses any other certificate.
Future<String?> presentedFingerprint(Uri server) async {
  final port = server.hasPort ? server.port : 443;
  const timeout = Duration(seconds: 10);
  try {
    final socket = await SecureSocket.connect(server.host, port, timeout: timeout);
    socket.destroy();
    return null;
  } on HandshakeException {
    // Self-signed or otherwise unknown: read it below.
  } on SocketException {
    throw const ApiException(ApiFailure.network);
  } on TimeoutException {
    throw const ApiException(ApiFailure.network);
  }
  String? fingerprint;
  try {
    final socket = await SecureSocket.connect(
      server.host,
      port,
      timeout: timeout,
      onBadCertificate: (cert) {
        fingerprint = certFingerprint(cert.der);
        return true;
      },
    );
    socket.destroy();
  } on SocketException {
    throw const ApiException(ApiFailure.network);
  } on TimeoutException {
    throw const ApiException(ApiFailure.network);
  }
  if (fingerprint == null) throw const ApiException(ApiFailure.certificate);
  return fingerprint;
}

/// The only HTTP client of the app. With a [fingerprint] it accepts that
/// certificate and no other; without one it applies the system's validation.
class ApiClient {
  ApiClient(this.server, {this.fingerprint, this.token})
      : _http = _newHttpClient(fingerprint);

  final Uri server;
  final String? fingerprint;
  final String? token;
  final HttpClient _http;

  static HttpClient _newHttpClient(String? pinned) {
    if (pinned == null) return HttpClient();
    return HttpClient(context: SecurityContext(withTrustedRoots: false))
      ..badCertificateCallback =
          (cert, host, port) => certFingerprint(cert.der) == pinned;
  }

  Future<Object?> get(String path) => _send('GET', path);

  Future<Object?> post(String path, [Object? body]) => _send('POST', path, body);

  Future<Object?> delete(String path) => _send('DELETE', path);

  Future<Object?> _send(String method, String path, [Object? body]) async {
    try {
      final request = await _http
          .openUrl(method, server.replace(path: path))
          .timeout(const Duration(seconds: 15));
      final token = this.token;
      if (token != null) request.headers.set('Authorization', 'Bearer $token');
      if (body != null) {
        request.headers.contentType = ContentType.json;
        request.write(jsonEncode(body));
      }
      final response = await request.close().timeout(const Duration(seconds: 30));
      final text = await utf8.decodeStream(response);
      if (response.statusCode >= 400) {
        throw ApiException(
          ApiFailure.http,
          status: response.statusCode,
          code: _errorCode(text),
        );
      }
      return text.isEmpty ? null : jsonDecode(text);
    } on HandshakeException {
      throw const ApiException(ApiFailure.certificate);
    } on SocketException {
      throw const ApiException(ApiFailure.network);
    } on TimeoutException {
      throw const ApiException(ApiFailure.network);
    }
  }

  String? _errorCode(String body) {
    try {
      final error = (jsonDecode(body) as Map)['error'] as Map;
      return error['code'] as String?;
    } on Object {
      return null;
    }
  }

  void close() => _http.close(force: true);
}
