import 'package:material_ui/material_ui.dart';

/// Neutral grey theme: it keeps the Material default purple out of the app
/// until milestone M7 derives the real theme from its 3 base colours.
ThemeData buildTheme(Brightness brightness) {
  return ThemeData(
    colorScheme: ColorScheme.fromSeed(
      seedColor: const Color(0xFF202020),
      brightness: brightness,
      dynamicSchemeVariant: DynamicSchemeVariant.monochrome,
    ),
  );
}
