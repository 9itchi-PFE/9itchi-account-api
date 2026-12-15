# 9itchi Account API
Auth and identity hub: signup/login, email verification code, JWT access (15 min) + refresh (7 d, hashed, rotated), password reset (Mailgun), Google, LinkedIn and Microsoft sign-in, profile, photo, language, admin users and notes, account erasure across services. Port 8081, DB `users`.

## Conventions (shared by every 9itchi Go service)
- `handlers/` thin (validate, authorize, call service, JSON) -> `services/` all logic, returns `(T, *models.ApiError)` -> `repositories/` only Postgres, plain errors (`ErrNotFound`, `ErrConflict`). Error body `{"error": "..."}`.
- DB calls use `repositories.QueryTimeout`; multi-table writes `Store.WithTx`; never select bytea (`users.photo`) in list queries.
- Schema: add `migrations/NNNN_name.sql` (goose, embedded, runs at startup). Never edit a merged migration.
- Auth: `Authorization: Bearer` AES-GCM-wrapped HS256 JWT (claims `id`, `email`, `role`, `typ`, `exp`; access only). `/admin/*` = `RequireRole("admin")`. `/internal/*` = `x-api-key` (`INTERNAL_API_KEY`), blocked by nginx.
- Events: exchange `9itchi.events` (topic, routing key = event name), names in `core/events.go`; empty `RABBITMQ_URL` = `LogPublisher`.
- Env only, validated in `utils/config.go`. Common: `PORT`, `ENVIRONMENT`, `DATABASE_URL`, `ITCHI_SECRET_KEY`, `ITCHI_ENCRYPTION_KEY`, `INTERNAL_API_KEY`, `INTERNAL_API_KEY_REQUIRED`. Never log tokens, passwords, PII.
- Tests: `{resource}_test.go`, testify, func-field fakes (no testify/mock), success + error paths. Repo tests: `//go:build integration`, embedded Postgres (`PG_BINARIES` for local PG 16 binaries).
- Check: `gofmt -l .; go build ./... && go vet ./... && go test ./...`; `go test -tags integration -count=1 ./repositories/...`; `golangci-lint run --build-tags integration`.

## Routes
- Public: `GET /schools`; `POST /auth/signup|login|refresh|forgot-password|reset-password|verify-email|resend-verification`; `GET /auth/google|linkedin|microsoft`, `/auth/{google,linkedin,microsoft}/callback`.
- User: `POST /auth/logout`; `GET|PUT|DELETE /users/me`; `PUT /users/me/language`; `GET|PUT|DELETE /users/me/photo`; `GET /tutorials`, `POST /tutorials/:id/progress`, `POST /tutorials/:id/seen`.
- Admin: `GET /admin/users`, `GET|DELETE /admin/users/:id`, `PUT /admin/users/:id/suspend`, `GET|PUT /admin/users/:id/note`, `POST /admin/schools`, `PUT|DELETE /admin/schools/:code`, `GET|POST /admin/verification-exemptions`, `DELETE /admin/verification-exemptions/:domain`, `GET|POST /admin/tutorials`, `PUT /admin/tutorials/:id`. User payloads carry `last_login_at` (newest `refresh_tokens.created_at`, so each sign-in or refresh; null if never). `GET /admin/users` also takes `sort=last_login` (most recent sign-in first, never-signed-in last, then newest sign-up) and `created_after=<RFC 3339>` (only accounts created strictly after it; `total` is the count, used by the client for the new-students badge); other values are 400.
- Internal: `GET /internal/users/:id` (notification-api; payments-api reads `email`, `email_verified` for free grants).

## Data, peers, events
- Tables: `users` (`photo` bytea, one square JPEG <= 1 MiB; upload cap 5 MB before resize), `refresh_tokens` (`rotated_at`, `0012`: set by a rotation, cleared by logout or suspension), `password_resets`, `email_verifications` (`0010`, same shape as resets), `user_notes`, `schools` (code PK, `name_fr|en|ar`, `position`; seeded by `0009`), `verification_exemptions` (`0011`, `domain` PK, `created_by` admin, not per-user: erasure skips it). `users.email_verified` (`0008`). `tutorials`, `tutorial_progress`, `tutorial_welcomes` (`0013`, the latest; the last two cascade on account deletion).
- Eraser (`pkg/peers/eraser.go`): `DELETE /internal/users/:id` on email, resume, job, notification, chat, tracker, payments (in that order, 15 s each), then deletes the account. One failure keeps the account; retryable.
- Publishes `user.registered` (`{user_id}`) on the first OAuth sign-in or when a password signup verifies its email (at signup only for an exempt domain). Consumes nothing.
- Providers: `core.OAuthProvider` Google (`pkg/google`) + LinkedIn OIDC (`pkg/linkedin`) + Microsoft Entra ID OIDC (`pkg/microsoft`, `common` authority: any tenant + personal accounts), each 503 until its ID/secret are set; `Mailer` Mailgun, else `NoopMailer`.
- Env: `RABBITMQ_URL`, `FRONTEND_URL`, `ADMIN_EMAIL` + `ADMIN_PASSWORD` (bootstrap first admin), `{NOTIFICATION,PAYMENTS,RESUME,EMAIL,JOB,CHAT,TRACKER}_API_URL`, `GOOGLE_CLIENT_ID|SECRET|REDIRECT_URL`, `LINKEDIN_CLIENT_ID|SECRET|REDIRECT_URL`, `MICROSOFT_CLIENT_ID|SECRET|REDIRECT_URL`, `MAILGUN_API_KEY|DOMAIN|FROM_EMAIL|API_BASE|RATE_LIMIT`, `MUX_TOKEN_ID`, `MUX_TOKEN_SECRET` (or `MUX_API_KEY`).

## Domain rules
- Roles `candidate` | `admin`. Language `fr` | `en` | `ar` (default `fr`). Suspended = 403 on login and refresh.
- Refresh tokens are single use but a rotated one is accepted again for 30 s (`repositories.RefreshGrace`), so a response lost on the way back does not sign the student out; each replay issues a new pair. After the window it is 401. Logout (one token or all) and suspension end the window at once.
- Unknown-email login burns a dummy bcrypt compare; forgot-password always answers generically; reset code TTL 15 min.
- Email verification: signup returns 201 `{email, verification_required: true}` and no tokens; a 6-digit code (TTL 15 min, 5 attempts, HMAC-hashed) is emailed. `verify-email` returns the tokens. Login and refresh of an unverified candidate = 403 `email not verified` (login, password right, also resends a code). Resend and login send at most one code per minute; resend always answers generically. Admins never need it (bootstrap marks them verified).
- Verification exemptions: admins list email domains (exact match of the part after the last `@`, lower-cased, no subdomains; stored trimmed, lower-cased, without leading `@`, must be a hostname with a dot, no `*.`) whose signups skip the code: signup returns 201 with the `verify-email` payload plus `verification_required: false` and `email`, and publishes `user.registered`. `users.email_verified` stays false, but while the domain is exempt both the JWT claim `email_verified` (student discount) and `GET /internal/users/:id` `email_verified` (payments-api free grants) say true; removing the domain turns them false (token at the next refresh). Login and refresh of an unverified user pass while the domain is exempt (checked each time); removing the domain brings back the 403 and the code at login.
- Code emails (`pkg/mailgun/template.go`) in fr/en/ar from `users.language`, same look as notification-api emails.
- OAuth: failure redirects to frontend with `error=<provider>_failed`; tokens in URL fragment; OAuth users get a password-less account (random hash); verified email required; sign-in sets `users.email_verified`, carried as JWT claim `email_verified` (payments-api student discount). Password signups are verified by the emailed code.
- Profile: LinkedIn/GitHub URLs reduced to canonical handles (other hosts refused); phone stored without spaces.
- Schools: the list students pick from (`GET /schools`, public) is kept by admins; the code (`[A-Z0-9_-]{2,20}`, upper-cased) is what `users.school` stores and never changes, only the three names can be edited. Removing a school leaves users who chose it untouched. The client adds its own "Other" entry.
- Subscription data lives only in payments-api (no `users.plan_id`).

- Video tutorials: files live at Mux (`core.VideoHost`, `pkg/mux`, direct upload from the admin's browser with `FRONTEND_URL` as CORS origin, public playback). A video still preparing is asked about on each list read. 90 % watched = completed; progress uses the length Mux measured. One popup video (`welcome`), published only: every student, old or new, gets it once (`tutorial_welcomes` keyed by user and video), so marking another video pops up again.

## Gotchas
- `pkg/notification` and `pkg/payments` clients are unused stubs.
- LinkedIn app keys still to create; check the 7 peer URLs in production before testing deletion.
- Microsoft: identity read from the ID token of the token endpoint (no signature check; `aud`, `iss` = `https://login.microsoftonline.com/{tid}/v2.0`, `exp` checked). Email trusted only when `xms_edov` is true or `tid` is the personal-account tenant `9188040d-6c67-4c5b-b112-36a304b66dad` (nOAuth); else `microsoft_failed`. Entra app: multi-tenant + personal accounts, optional ID-token claims `email` and `xms_edov`, redirect URI = `MICROSOFT_REDIRECT_URL`. Microsoft creds still pending.
