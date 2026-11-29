import 'package:flutter_test/flutter_test.dart';
import 'package:omnilibrary/main.dart';

void main() {
  testWidgets('shows the app name', (tester) async {
    await tester.pumpWidget(const OmniLibraryApp());

    expect(find.text('OmniLibrary'), findsOneWidget);
  });
}
