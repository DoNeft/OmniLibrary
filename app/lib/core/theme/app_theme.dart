import 'package:material_ui/material_ui.dart';

/// The three colours a theme variant is made of. Every other tint is computed
/// from them in [buildTheme], so a new variant is three values and nothing else.
class BaseColors {
  const BaseColors({
    required this.background,
    required this.text,
    required this.accent,
  });

  final Color background;
  final Color text;
  final Color accent;
}

const lightColors = BaseColors(
  background: Color(0xFFF7F6F3),
  text: Color(0xFF1A1A1A),
  accent: Color(0xFF2F5D8A),
);

const darkColors = BaseColors(
  background: Color(0xFF121212),
  text: Color(0xFFE8E6E1),
  accent: Color(0xFF7FA6CC),
);

ThemeData buildTheme(Brightness brightness) {
  final base = brightness == Brightness.light ? lightColors : darkColors;
  // A tint of the text colour over the background: stays neutral in both variants.
  Color tint(double amount) =>
      Color.lerp(base.background, base.text, amount)!;

  final line = tint(0.14);
  final scheme = ColorScheme(
    brightness: brightness,
    primary: base.accent,
    onPrimary: base.background,
    secondary: base.accent,
    onSecondary: base.background,
    error: Color.lerp(base.text, const Color(0xFFC0392B), 0.8)!,
    onError: base.background,
    surface: base.background,
    onSurface: base.text,
    onSurfaceVariant: tint(0.62),
    surfaceContainerLow: tint(0.03),
    surfaceContainer: tint(0.05),
    surfaceContainerHigh: tint(0.08),
    outline: line,
    outlineVariant: tint(0.08),
  );

  const radius = BorderRadius.all(Radius.circular(6));
  return ThemeData(
    colorScheme: scheme,
    scaffoldBackgroundColor: base.background,
    dividerColor: line,
    dividerTheme: DividerThemeData(color: line, thickness: 1, space: 1),
    splashFactory: NoSplash.splashFactory,
    inputDecorationTheme: InputDecorationTheme(
      border: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: line),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: line),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: base.accent, width: 1),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        shape: const RoundedRectangleBorder(borderRadius: radius),
        elevation: 0,
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        shape: const RoundedRectangleBorder(borderRadius: radius),
        side: BorderSide(color: line),
      ),
    ),
    cardTheme: CardThemeData(
      elevation: 0,
      color: scheme.surfaceContainerLow,
      shape: RoundedRectangleBorder(
        borderRadius: radius,
        side: BorderSide(color: line),
      ),
    ),
  );
}
