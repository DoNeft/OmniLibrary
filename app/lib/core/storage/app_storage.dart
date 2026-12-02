import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:material_ui/material_ui.dart';

/// The server this device is signed in to. [fingerprint] is null when the
/// server's certificate is trusted by the system (nothing is pinned).
class SavedServer {
  const SavedServer({required this.url, required this.token, this.fingerprint});

  factory SavedServer.fromJson(Map<String, dynamic> json) => SavedServer(
        url: json['url'] as String,
        token: json['token'] as String,
        fingerprint: json['fingerprint'] as String?,
      );

  final String url;
  final String token;
  final String? fingerprint;

  Map<String, dynamic> toJson() =>
      {'url': url, 'token': token, 'fingerprint': fingerprint};
}

/// Device-wide preferences. [language] is `fr`, `en`, or null to follow the system.
class Settings {
  const Settings({this.themeMode = ThemeMode.system, this.language});

  factory Settings.fromJson(Map<String, dynamic> json) => Settings(
        themeMode: ThemeMode.values.asNameMap()[json['theme']] ?? ThemeMode.system,
        language: json['language'] as String?,
      );

  final ThemeMode themeMode;
  final String? language;

  Map<String, dynamic> toJson() => {'theme': themeMode.name, 'language': language};
}

/// Everything the app keeps on the device lives in the system's secure
/// storage (Keystore on Android, DPAPI on Windows): the token needs it, and
/// the preferences are two words, not worth a second mechanism.
class AppStorage {
  AppStorage([FlutterSecureStorage? storage])
      : _storage = storage ?? const FlutterSecureStorage();

  static const _serverKey = 'server';
  static const _settingsKey = 'settings';

  final FlutterSecureStorage _storage;

  Future<SavedServer?> readServer() async => _read(_serverKey, SavedServer.fromJson);

  Future<void> saveServer(SavedServer server) =>
      _storage.write(key: _serverKey, value: jsonEncode(server.toJson()));

  Future<void> clearServer() => _storage.delete(key: _serverKey);

  Future<Settings> readSettings() async =>
      await _read(_settingsKey, Settings.fromJson) ?? const Settings();

  Future<void> saveSettings(Settings settings) =>
      _storage.write(key: _settingsKey, value: jsonEncode(settings.toJson()));

  Future<T?> _read<T>(String key, T Function(Map<String, dynamic>) parse) async {
    final text = await _storage.read(key: key);
    if (text == null) return null;
    try {
      return parse(jsonDecode(text) as Map<String, dynamic>);
    } on Object {
      return null; // unreadable: behave as on a first launch
    }
  }
}
