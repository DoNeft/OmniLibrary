import 'package:material_ui/material_ui.dart' show TextField;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:omnilibrary/core/api/api_client.dart';
import 'package:omnilibrary/core/state/providers.dart';
import 'package:omnilibrary/core/storage/app_storage.dart';
import 'package:omnilibrary/main.dart';

class FakeApi extends ApiClient {
  FakeApi(super.server, this.calls, this.answer);

  final List<String> calls;
  final Object? Function(String call) answer;

  Future<Object?> _call(String call) async {
    calls.add(call);
    final result = answer(call);
    if (result is ApiException) throw result;
    return result;
  }

  @override
  Future<Object?> get(String path) => _call('GET $path');

  @override
  Future<Object?> post(String path, [Object? body]) => _call('POST $path');

  @override
  Future<Object?> delete(String path) => _call('DELETE $path');
}

const _pin = 'AA:BB:CC';

void main() {
  late List<String> calls;
  late ProviderContainer container;

  Future<void> start(
    WidgetTester tester, {
    required String? presented,
    required Object? Function(String call) answer,
    SavedServer? saved,
  }) async {
    FlutterSecureStorage.setMockInitialValues({});
    calls = [];
    final boot = Boot(AppStorage(), const Settings(), saved);
    final scope = ProviderScope(
      overrides: [
        bootProvider.overrideWithValue(boot),
        probeProvider.overrideWithValue((_) async => presented),
        clientFactoryProvider.overrideWithValue((server, _) => FakeApi(server, calls, answer)),
      ],
      child: const OmniLibraryApp(),
    );
    await tester.pumpWidget(scope);
    container = ProviderScope.containerOf(tester.element(find.byType(OmniLibraryApp)));
  }

  Future<void> enterAddress(WidgetTester tester) async {
    await tester.tap(find.text('Connect to a server'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'nas.local:8080');
    await tester.tap(find.text('Continue'));
    await tester.pumpAndSettle();
  }

  Future<void> signIn(WidgetTester tester, {required String button}) async {
    final fields = find.byType(TextField);
    await tester.enterText(fields.at(fields.evaluate().length - 2), 'anna');
    await tester.enterText(fields.at(fields.evaluate().length - 1), 'a-long-password');
    await tester.tap(find.text(button));
    await tester.pumpAndSettle();
  }

  Object? server(String call, {bool setup = false}) => switch (call) {
        'GET /api/v1/info' => {'setup_required': setup},
        'POST /api/v1/auth/login' => {'token': 'tok'},
        _ => null,
      };

  testWidgets('a self-signed server is pinned once the fingerprint is confirmed', (tester) async {
    await start(tester, presented: _pin, answer: server);
    await enterAddress(tester);

    expect(find.text(_pin), findsOneWidget);
    expect(calls, isEmpty, reason: 'nothing is requested before the person trusts the server');

    await tester.tap(find.text('Trust this server'));
    await tester.pumpAndSettle();
    await signIn(tester, button: 'Sign in');

    final saved = container.read(serverProvider)!;
    expect((saved.url, saved.fingerprint, saved.token), ('https://nas.local:8080', _pin, 'tok'));
    expect(find.text('Library'), findsWidgets);
  });

  testWidgets('a publicly trusted server skips the fingerprint step', (tester) async {
    await start(tester, presented: null, answer: server);
    await enterAddress(tester);
    await signIn(tester, button: 'Sign in');

    expect(container.read(serverProvider)!.fingerprint, isNull);
  });

  testWidgets('a new server is set up before the sign-in', (tester) async {
    await start(tester, presented: null, answer: (c) => server(c, setup: true));
    await enterAddress(tester);
    await tester.enterText(find.byType(TextField).first, '123456');
    await signIn(tester, button: 'Create the account');

    expect(calls, ['GET /api/v1/info', 'POST /api/v1/setup', 'POST /api/v1/auth/login']);
    expect(container.read(serverProvider), isNotNull);
  });

  testWidgets('wrong credentials show the server\'s reason and keep the person there', (tester) async {
    await start(
      tester,
      presented: null,
      answer: (c) => c == 'POST /api/v1/auth/login'
          ? const ApiException(ApiFailure.http, status: 401, code: 'invalid_credentials')
          : server(c),
    );
    await enterAddress(tester);
    await signIn(tester, button: 'Sign in');

    expect(find.text('Wrong name or password.'), findsOneWidget);
    expect(container.read(serverProvider), isNull);
  });

  testWidgets('an address that is not https is refused without any request', (tester) async {
    await start(tester, presented: null, answer: server);
    await tester.tap(find.text('Connect to a server'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'http://nas.local');
    await tester.tap(find.text('Continue'));
    await tester.pumpAndSettle();

    expect(find.text('This address is not valid.'), findsOneWidget);
    expect(calls, isEmpty);
  });

  testWidgets('disconnecting forgets the server and goes back to the welcome screen', (tester) async {
    const saved = SavedServer(url: 'https://nas.local', token: 'tok', fingerprint: _pin);
    await start(tester, presented: null, answer: server, saved: saved);
    expect(find.text('Library'), findsWidgets);

    await container.read(serverProvider.notifier).forget();
    await tester.pumpAndSettle();

    expect(find.text('Connect to a server'), findsOneWidget);
    expect(await AppStorage().readServer(), isNull);
  });
}
