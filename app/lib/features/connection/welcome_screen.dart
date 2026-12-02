import 'dart:io';

import 'package:material_ui/material_ui.dart';
import 'package:omnilibrary/features/connection/connect_screen.dart';
import 'package:omnilibrary/l10n/app_localizations.dart';

/// First launch: host here (Windows only) or connect to a server.
class WelcomeScreen extends StatelessWidget {
  const WelcomeScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 360),
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  'OL',
                  textAlign: TextAlign.center,
                  style: Theme.of(context).textTheme.displayMedium,
                ),
                const SizedBox(height: 40),
                if (Platform.isWindows) ...[
                  // The embedded server arrives with the install modes (M13).
                  OutlinedButton(onPressed: null, child: Text(l.hostHere)),
                  Padding(
                    padding: const EdgeInsets.only(top: 4, bottom: 16),
                    child: Text(
                      l.hostHereUnavailable,
                      textAlign: TextAlign.center,
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ),
                ],
                FilledButton(
                  onPressed: () => Navigator.of(context).push(
                    MaterialPageRoute<void>(builder: (_) => const ConnectScreen()),
                  ),
                  child: Text(l.connectToServer),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
