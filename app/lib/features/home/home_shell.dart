import 'package:material_ui/material_ui.dart';
import 'package:omnilibrary/features/settings/settings_screen.dart';
import 'package:omnilibrary/l10n/app_localizations.dart';

/// Side bar on a wide window (Windows), bottom bar on a narrow one (Android).
class HomeShell extends StatefulWidget {
  const HomeShell({super.key});

  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  var _index = 0;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final destinations = [
      (Icons.photo_library_outlined, l.library),
      (Icons.settings_outlined, l.settings),
    ];
    // The library grid arrives with M8.
    final page = [Center(child: Text(l.noMedia)), const SettingsScreen()][_index];

    if (MediaQuery.sizeOf(context).width >= 720) {
      return Scaffold(
        body: Row(
          children: [
            NavigationRail(
              selectedIndex: _index,
              onDestinationSelected: (i) => setState(() => _index = i),
              labelType: NavigationRailLabelType.all,
              destinations: [
                for (final (icon, label) in destinations)
                  NavigationRailDestination(icon: Icon(icon), label: Text(label)),
              ],
            ),
            const VerticalDivider(),
            Expanded(child: page),
          ],
        ),
      );
    }
    return Scaffold(
      body: SafeArea(child: page),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _index,
        onDestinationSelected: (i) => setState(() => _index = i),
        destinations: [
          for (final (icon, label) in destinations)
            NavigationDestination(icon: Icon(icon), label: label),
        ],
      ),
    );
  }
}
