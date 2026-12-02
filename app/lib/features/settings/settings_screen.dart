import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omnilibrary/core/api/api_client.dart';
import 'package:omnilibrary/core/state/providers.dart';
import 'package:omnilibrary/core/storage/app_storage.dart';
import 'package:omnilibrary/features/settings/devices_section.dart';
import 'package:omnilibrary/l10n/app_localizations.dart';

class SettingsScreen extends ConsumerWidget {
  const SettingsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final settings = ref.watch(settingsProvider);
    final server = ref.watch(serverProvider)!;
    final heading = Theme.of(context).textTheme.titleSmall;
    const gap = SizedBox(height: 24);

    void update(ThemeMode mode, String? language) =>
        ref.read(settingsProvider.notifier).update(Settings(themeMode: mode, language: language));

    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 640),
        child: ListView(
          padding: const EdgeInsets.all(24),
          children: [
            Text(l.theme, style: heading),
            const SizedBox(height: 8),
            SegmentedButton<ThemeMode>(
              segments: [
                ButtonSegment(value: ThemeMode.system, label: Text(l.themeSystem)),
                ButtonSegment(value: ThemeMode.light, label: Text(l.themeLight)),
                ButtonSegment(value: ThemeMode.dark, label: Text(l.themeDark)),
              ],
              selected: {settings.themeMode},
              onSelectionChanged: (s) => update(s.first, settings.language),
            ),
            gap,
            Text(l.language, style: heading),
            const SizedBox(height: 8),
            SegmentedButton<String>(
              segments: [
                ButtonSegment(value: '', label: Text(l.languageSystem)),
                const ButtonSegment(value: 'fr', label: Text('Français')),
                const ButtonSegment(value: 'en', label: Text('English')),
              ],
              selected: {settings.language ?? ''},
              onSelectionChanged: (s) =>
                  update(settings.themeMode, s.first.isEmpty ? null : s.first),
            ),
            gap,
            Text(l.server, style: heading),
            const SizedBox(height: 8),
            SelectableText(server.url),
            const SizedBox(height: 4),
            SelectableText(
              server.fingerprint == null
                  ? l.publicCertificate
                  : '${l.fingerprint} : ${server.fingerprint}',
              style: Theme.of(context).textTheme.bodySmall,
            ),
            const SizedBox(height: 12),
            Align(
              alignment: Alignment.centerLeft,
              child: OutlinedButton(
                onPressed: () => _disconnect(ref),
                child: Text(l.disconnect),
              ),
            ),
            gap,
            Text(l.devices, style: heading),
            const SizedBox(height: 8),
            const DevicesSection(),
          ],
        ),
      ),
    );
  }

  Future<void> _disconnect(WidgetRef ref) async {
    try {
      await ref.read(apiProvider)!.post('/api/v1/auth/logout');
    } on ApiException {
      // The token is dropped from the device either way; the server expires it.
    }
    await ref.read(serverProvider.notifier).forget();
  }
}
