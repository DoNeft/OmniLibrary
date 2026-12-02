import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omnilibrary/core/api/api_client.dart';
import 'package:omnilibrary/core/state/providers.dart';
import 'package:omnilibrary/core/storage/app_storage.dart';
import 'package:omnilibrary/features/connection/error_text.dart';
import 'package:omnilibrary/l10n/app_localizations.dart';

enum _Step { address, confirm, account }

/// Address, then the fingerprint to confirm for a self-signed server, then
/// the first setup (a new server only) and the sign-in.
class ConnectScreen extends ConsumerStatefulWidget {
  const ConnectScreen({super.key});

  @override
  ConsumerState<ConnectScreen> createState() => _ConnectScreenState();
}

class _ConnectScreenState extends ConsumerState<ConnectScreen> {
  final _address = TextEditingController();
  final _code = TextEditingController();
  final _name = TextEditingController();
  final _password = TextEditingController();

  var _step = _Step.address;
  var _busy = false;
  String? _error;
  Uri? _server;
  String? _fingerprint;
  var _setupRequired = false;

  @override
  void dispose() {
    _address.dispose();
    _code.dispose();
    _name.dispose();
    _password.dispose();
    super.dispose();
  }

  /// Runs one step: shows the wait, then the error if it fails.
  Future<void> _run(Future<void> Function() step) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await step();
    } on Object catch (e) {
      if (mounted) setState(() => _error = errorText(AppLocalizations.of(context), e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _checkAddress() => _run(() async {
        final server = parseServerAddress(_address.text);
        if (server == null) {
          setState(() => _error = AppLocalizations.of(context).invalidAddress);
          return;
        }
        _server = server;
        _fingerprint = await ref.read(probeProvider)(server);
        if (_fingerprint == null) {
          await _loadInfo();
        } else {
          setState(() => _step = _Step.confirm);
        }
      });

  Future<void> _trust() => _run(_loadInfo);

  Future<void> _loadInfo() async {
    final client = ref.read(clientFactoryProvider)(_server!, _fingerprint);
    try {
      final info = await client.get('/api/v1/info') as Map<String, dynamic>;
      _setupRequired = info['setup_required'] == true;
    } finally {
      client.close();
    }
    setState(() => _step = _Step.account);
  }

  Future<void> _submit() => _run(() async {
        final client = ref.read(clientFactoryProvider)(_server!, _fingerprint);
        try {
          if (_setupRequired) {
            await client.post('/api/v1/setup', {
              'code': _code.text.trim(),
              'name': _name.text.trim(),
              'password': _password.text,
            });
            // The setup works once: if the sign-in below fails, a retry must not repeat it.
            setState(() => _setupRequired = false);
          }
          final login = await client.post('/api/v1/auth/login', {
            'name': _name.text.trim(),
            'password': _password.text,
            'device_name': '${Platform.localHostname} (${Platform.operatingSystem})',
          }) as Map<String, dynamic>;
          await ref.read(serverProvider.notifier).save(SavedServer(
                url: _server.toString(),
                token: login['token'] as String,
                fingerprint: _fingerprint,
              ));
        } finally {
          client.close();
        }
        if (mounted) Navigator.of(context).popUntil((route) => route.isFirst);
      });

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(_step == _Step.account && _setupRequired ? l.setupTitle : l.connectToServer),
      ),
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ..._fields(l, theme),
                if (_error != null)
                  Padding(
                    padding: const EdgeInsets.only(top: 16),
                    child: Text(_error!, style: TextStyle(color: theme.colorScheme.error)),
                  ),
                const SizedBox(height: 24),
                _actions(l),
              ],
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _fields(AppLocalizations l, ThemeData theme) {
    switch (_step) {
      case _Step.address:
        return [
          TextField(
            controller: _address,
            enabled: !_busy,
            autofocus: true,
            keyboardType: TextInputType.url,
            decoration: InputDecoration(labelText: l.serverAddress),
            onSubmitted: (_) => _checkAddress(),
          ),
        ];
      case _Step.confirm:
        return [
          Text(l.confirmServerTitle, style: theme.textTheme.titleMedium),
          const SizedBox(height: 8),
          Text(l.confirmServerBody),
          const SizedBox(height: 16),
          SelectableText(
            _fingerprint!,
            style: theme.textTheme.bodyMedium?.copyWith(fontFamily: 'monospace'),
          ),
        ];
      case _Step.account:
        return [
          if (_setupRequired) ...[
            TextField(
              controller: _code,
              enabled: !_busy,
              decoration: InputDecoration(labelText: l.setupCode, helperText: l.setupCodeHelp),
            ),
            const SizedBox(height: 16),
          ],
          TextField(
            controller: _name,
            enabled: !_busy,
            autofocus: true,
            decoration: InputDecoration(labelText: l.accountName),
          ),
          const SizedBox(height: 16),
          TextField(
            controller: _password,
            enabled: !_busy,
            obscureText: true,
            decoration: InputDecoration(labelText: l.password),
            onSubmitted: (_) => _submit(),
          ),
        ];
    }
  }

  Widget _actions(AppLocalizations l) {
    return switch (_step) {
      _Step.address => FilledButton(
          onPressed: _busy ? null : _checkAddress,
          child: Text(l.continueAction),
        ),
      _Step.confirm => Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            FilledButton(onPressed: _busy ? null : _trust, child: Text(l.trustServer)),
            const SizedBox(height: 8),
            OutlinedButton(
              onPressed: _busy ? null : () => setState(() => _step = _Step.address),
              child: Text(l.cancel),
            ),
          ],
        ),
      _Step.account => FilledButton(
          onPressed: _busy ? null : _submit,
          child: Text(_setupRequired ? l.createAccount : l.signIn),
        ),
    };
  }
}
