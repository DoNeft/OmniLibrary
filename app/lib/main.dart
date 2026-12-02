import 'package:flutter_localizations/flutter_localizations.dart' show GlobalWidgetsLocalizations;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omnilibrary/core/state/providers.dart';
import 'package:omnilibrary/core/storage/app_storage.dart';
import 'package:omnilibrary/core/theme/app_theme.dart';
import 'package:omnilibrary/features/connection/welcome_screen.dart';
import 'package:omnilibrary/features/home/home_shell.dart';
import 'package:omnilibrary/l10n/app_localizations.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final storage = AppStorage();
  final boot = Boot(storage, await storage.readSettings(), await storage.readServer());
  runApp(ProviderScope(
    overrides: [bootProvider.overrideWithValue(boot)],
    child: const OmniLibraryApp(),
  ));
}

class OmniLibraryApp extends ConsumerWidget {
  const OmniLibraryApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final settings = ref.watch(settingsProvider);
    final signedIn = ref.watch(serverProvider) != null;
    return MaterialApp(
      onGenerateTitle: (context) => 'OmniLibrary',
      theme: buildTheme(Brightness.light),
      darkTheme: buildTheme(Brightness.dark),
      themeMode: settings.themeMode,
      locale: settings.language == null ? null : Locale(settings.language!),
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      home: signedIn ? const HomeShell() : const WelcomeScreen(),
    );
  }
}
