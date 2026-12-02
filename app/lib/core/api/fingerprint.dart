import 'dart:typed_data';

import 'package:crypto/crypto.dart';

/// Fingerprint of a certificate as the server publishes it in `/info`: the
/// SHA-256 of the public key, in uppercase hexadecimal separated by colons.
/// It covers the key, not the certificate, so a renewed certificate keeps it.
///
/// `dart:io` only exposes the whole certificate, so the key is cut out of the
/// DER encoding by hand.
String certFingerprint(Uint8List certDer) {
  final tbs = _children(_content(certDer, 0)).first;
  final fields = _children(_content(tbs, 0));
  // Fields: [version], serial, signature, issuer, validity, subject, key.
  final hasVersion = fields.first[0] == 0xA0;
  final spki = fields[hasVersion ? 6 : 5];
  return sha256
      .convert(spki)
      .bytes
      .map((b) => b.toRadixString(16).padLeft(2, '0').toUpperCase())
      .join(':');
}

/// The element starting at [pos] in [bytes]: where its content starts and ends.
(int, int) _bounds(Uint8List bytes, int pos) {
  var i = pos + 1;
  var length = bytes[i++];
  if (length & 0x80 != 0) {
    final count = length & 0x7F;
    length = 0;
    for (var k = 0; k < count; k++) {
      length = (length << 8) | bytes[i++];
    }
  }
  return (i, i + length);
}

Uint8List _content(Uint8List bytes, int pos) {
  final (start, end) = _bounds(bytes, pos);
  return Uint8List.sublistView(bytes, start, end);
}

/// The elements side by side in [content], each with its own header.
List<Uint8List> _children(Uint8List content) {
  final elements = <Uint8List>[];
  var pos = 0;
  while (pos < content.length) {
    final (_, end) = _bounds(content, pos);
    elements.add(Uint8List.sublistView(content, pos, end));
    pos = end;
  }
  return elements;
}
