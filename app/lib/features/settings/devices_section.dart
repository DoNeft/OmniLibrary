import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omnilibrary/core/state/providers.dart';
import 'package:omnilibrary/features/connection/error_text.dart';
import 'package:omnilibrary/l10n/app_localizations.dart';

class Device {
  const Device(this.id, this.name, this.lastSeen, this.current);

  final String id;
  final String name;
  final DateTime lastSeen;
  final bool current;
}

final devicesProvider = FutureProvider.autoDispose<List<Device>>((ref) async {
  final body = await ref.watch(apiProvider)!.get('/api/v1/auth/sessions') as Map<String, dynamic>;
  return [
    for (final item in body['items'] as List)
      Device(
        item['id'] as String,
        item['device_name'] as String,
        DateTime.parse(item['last_seen_at'] as String).toLocal(),
        item['current'] as bool,
      ),
  ];
});

class DevicesSection extends ConsumerWidget {
  const DevicesSection({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    return ref.watch(devicesProvider).when(
          loading: () => const LinearProgressIndicator(),
          error: (e, _) => Text(errorText(l, e)),
          data: (devices) => Column(
            children: [
              for (final device in devices)
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(device.name),
                  subtitle: Text(
                    device.current ? l.thisDevice : l.lastSeen(device.lastSeen),
                  ),
                  trailing: device.current
                      ? null
                      : TextButton(
                          onPressed: () async {
                            await ref.read(apiProvider)!.delete('/api/v1/auth/sessions/${device.id}');
                            ref.invalidate(devicesProvider);
                          },
                          child: Text(l.revoke),
                        ),
                ),
            ],
          ),
        );
  }
}
