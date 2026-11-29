import 'package:material_ui/material_ui.dart';
import 'package:omnilibrary/core/theme/app_theme.dart';

void main() => runApp(const OmniLibraryApp());

class OmniLibraryApp extends StatelessWidget {
  const OmniLibraryApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'OmniLibrary',
      theme: buildTheme(Brightness.light),
      darkTheme: buildTheme(Brightness.dark),
      home: const Scaffold(body: Center(child: Text('OmniLibrary'))),
    );
  }
}
