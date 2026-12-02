import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:omnilibrary/core/api/api_client.dart';
import 'package:omnilibrary/core/storage/app_storage.dart';

/// What `main` reads from the device before the first frame, so no screen
/// ever waits for the storage.
class Boot {
  const Boot(this.storage, this.settings, this.server);

  final AppStorage storage;
  final Settings settings;
  final SavedServer? server;
}

final bootProvider = Provider<Boot>((ref) => throw StateError('bootProvider is set in main'));

class SettingsNotifier extends Notifier<Settings> {
  @override
  Settings build() => ref.read(bootProvider).settings;

  void update(Settings settings) {
    state = settings;
    ref.read(bootProvider).storage.saveSettings(settings);
  }
}

final settingsProvider = NotifierProvider<SettingsNotifier, Settings>(SettingsNotifier.new);

class ServerNotifier extends Notifier<SavedServer?> {
  @override
  SavedServer? build() => ref.read(bootProvider).server;

  Future<void> save(SavedServer server) async {
    await ref.read(bootProvider).storage.saveServer(server);
    state = server;
  }

  Future<void> forget() async {
    await ref.read(bootProvider).storage.clearServer();
    state = null;
  }
}

final serverProvider = NotifierProvider<ServerNotifier, SavedServer?>(ServerNotifier.new);

/// The client of the signed-in server; null before the first connection.
final apiProvider = Provider<ApiClient?>((ref) {
  final server = ref.watch(serverProvider);
  if (server == null) return null;
  final client = ApiClient(
    Uri.parse(server.url),
    fingerprint: server.fingerprint,
    token: server.token,
  );
  ref.onDispose(client.close);
  return client;
});

/// The two network steps of the connection screen, replaceable in tests.
final probeProvider = Provider<Future<String?> Function(Uri)>((ref) => presentedFingerprint);

final clientFactoryProvider = Provider<ApiClient Function(Uri, String?)>(
  (ref) => (server, fingerprint) => ApiClient(server, fingerprint: fingerprint),
);
