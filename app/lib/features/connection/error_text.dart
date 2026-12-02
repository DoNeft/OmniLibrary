import 'package:omnilibrary/core/api/api_client.dart';
import 'package:omnilibrary/l10n/app_localizations.dart';

/// What to tell the person about a failed call, from the server's error code.
String errorText(AppLocalizations l, Object error) {
  if (error is! ApiException) return l.genericError;
  return switch (error.kind) {
    ApiFailure.network => l.networkError,
    ApiFailure.certificate => l.certificateError,
    ApiFailure.http => switch (error.code) {
        'invalid_credentials' => l.invalidCredentials,
        'too_many_attempts' => l.tooManyAttempts,
        'invalid_setup_code' => l.invalidSetupCode,
        'setup_done' => l.setupDone,
        _ => l.genericError,
      },
  };
}
