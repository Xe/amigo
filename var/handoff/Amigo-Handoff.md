# Amigo — implementation handoff

25 December 2026 · Product requirements, architecture and acceptance tests

## Start here

Build a private, mobile-first family gift registry. A family member posts something they would like. Anyone else in the group can buy it and mark it purchased. Other shoppers can avoid buying duplicates. The person who asked for it still gets a surprise.

Open [Amigo.html](Amigo.html) in a browser. This is the final bilingual mockup, revision 2. Keep it beside this document. It contains the artwork and compiled CSS and works offline. Use it as a visual reference and a set of example states. Build the application in Go with server-rendered HTML.

**There is no draw.** This decision supersedes earlier Secret Santa plans. Remove random matching, assignments, exclusions, draw dates, recipient reveals, redraws, match history, and one-gift-per-person limits. A recipient is the owner of a gift request. Anyone may buy multiple gifts for any other participant. Marking a purchase records a real-world action. The app does not collect payment or place orders.

### Walk through the mockup

1. As Xe, mark Marina’s CA$35 ceramic mug purchased. Xe sees “You bought this” and can undo it.
2. Switch to Lucas. He sees “Already purchased” without the buyer’s identity or an undo action.
3. Switch to Marina. Her mug looks exactly as it did before the purchase. She can shop for Lucas’s book.
4. Switch back to Xe and undo. Lucas can buy the mug again.
5. Open Request, inspect the fields, switch languages and try both themes. Repeat at phone width.

The sample switcher, checkbox state, fragment links and draft form simulate a UI. The draft does not post and state is not durable. **Never ship the preview switcher, hidden alternative states or the mockup itself as a production route.** The mockup includes every viewer’s state in its source. The real app must send each viewer only authorized data. Validate appearance in a browser during implementation. The prototype has had structural checks but no visual browser QA.

## Release priorities

| Priority | Scope |
| --- | --- |
| First usable family release | Private groups, invitations, passwordless sign-in, event details and RSVP, gift requests and personal wishlists, feed, comments, hearts, purchase and undo, English and Brazilian Portuguese, light and dark themes, monitoring and tests |
| Follow-up family features | Managed profiles, optional photos and gift preferences, priority, delivery addresses for mailed gifts, anonymous questions, automated reminders and more recovery options |
| Later seasons | Reuse groups, copy event settings, opt in to carrying wishes forward, archive previous holidays, add languages |

These priorities are suggested sequencing. Preserve the privacy, stack, language and currency requirements from the first commit. The sections marked “default” document implementation choices the family has not explicitly settled.

## Product behaviour

### Accounts, groups and holidays

- Target roughly 3–100 members per group. Smaller groups still work. No minimum for matching.
- Use an account for authentication and a profile for a family member. Start with one profile per account. Support Unicode display names, accents, emoji, optional avatar, preferred locale, time zone and appearance. Allow users to end other sessions, export their data and delete their account.
- A person can belong to several private groups. Choose the last authorized group on sign-in, with a clear group switcher. A new user can accept an invitation or create a group.
- Owners and delegated admins manage membership, revoke invitations, remove members, and manage events. Organizers can participate. Never give admins an exception to recipient secrecy. Protect the last owner from accidental removal.
- Share an expiring, revocable invitation link via a normal WhatsApp share link or copyable text. No automated WhatsApp API call is needed for manual sharing. Show a localized invitation page, authenticate before joining, prevent duplicate joins and support organizer approval for reusable links. Avoid leaking group details in link previews. A link is not a login credential.
- Keep the group between years. A holiday has a name, description, date, time zone, optional RSVP deadline, suggested spending limit, optional lower bound, and in-person or mailed delivery. Support accept, decline, pending responses, reminders, cancellation and archiving. Organizers see RSVP progress. The sample is Christmas 2026, 24 December, CA$50, six participants.
- Default to one selected event per feed. Only confirmed participants read or post event content. Other members see an invitation or RSVP screen. Allow switching when multiple events are active. Use draft, open, archived and cancelled states. Archived feeds are read-only. Do not automatically reveal purchases after the holiday.
- **Canadian dollars are the native currency.** Store CAD amounts as integer cents, parse decimal strings without floating point, and preserve CAD when switching languages. CA$50 is sample data. Default to a suggested limit with a gentle over-budget warning. Do not require exchange rates, convert to BRL, or infer currency from phone country.

### Home screen and requests

Use the illustrated winter banner, Amigo wordmark, serif headings, evergreen accents, rounded cards, responsive feed and event/member sidebar from the mockup. Preserve its warm family tone. On mobile keep the feed easy to reach with no horizontal scrolling. Use self-hosted assets, SVG icons and a fallback avatar. Keep sample names and illustrations in development fixtures.

- Navigation includes group feed, My wishlist, language switch and theme. Make account, group and event controls reachable without cluttering the feed.
- Start with a request composer and reverse-chronological feed. Cards show the requester, localized timestamp, notes, title, price if supplied, optional image, product link, permitted purchase controls, hearts and expandable comments. Include accessible pagination, an empty feed, empty wishlist, validation errors and permission failures.
- Create one canonical wish per request. It appears in the owner’s wishlist and by default as a post in the active event. A wishlist-only option leaves it off the feed. **Default** to keeping it visible to eligible shoppers on that event’s member wishlist. Explain the scope beside the option. Never publish a wish to another group implicitly.
- Authors can edit and withdraw their own requests. Changes appear in both places. Withdrawal hides the request immediately from shoppers. Use the same response for purchased and unpurchased items. Preserve a private record for the buyer and alert only that buyer to major edits or withdrawal. Avoid exposing purchase state by disabling edits or deletes.
- Allow a member to heart or unheart a post once and add comments. Authors can remove their comments. Moderation must respect purchase secrecy. Comments are visible to the requester. Label that clearly and never auto-post a purchase message or reaction.
- Include a buyer-only “Gifts I bought” view or filter for reviewing purchases and undoing mistakes. Do not expose a group-wide ledger.

| Request form | Requirement |
| --- | --- |
| Gift title / Nome do presente | Required, trim whitespace, support Unicode |
| Price (CAD) / Preço (CAD) | Optional, nonnegative, up to two decimal places. Accept 35.50 and 35,50. Distinguish missing from zero |
| Product link / Link do produto | Optional absolute HTTP or HTTPS URL. Escape output, reject unsafe schemes, never fetch arbitrary URLs for previews |
| Notes / Observações | Optional free text, retain line breaks and safely escape markup |
| Image, priority | Optional enhancements. Use private storage and validate uploads. Allow an ordinary request with no product URL or image |

Replace the preview notice with a real submit action, errors beside fields and a cancel route. Retain entered values after validation failure. Successful posts redirect to the new card. Add accessible text for actions represented by icons.

## Purchase privacy is the release gate

| Viewer | Available wish | Purchased wish |
| --- | --- | --- |
| Requester, including an organizer | Ordinary wish, own edit controls | Identical ordinary wish, same edit controls |
| Eligible shopper who buys | Mark as purchased | You bought this · Undo |
| Other eligible shopper | Mark as purchased | Already purchased, no buyer name or undo |
| Outsider or removed member | No access | No access |

- Derive the viewer from the verified session and check current membership and participation on every request. Reject self-purchases before reading purchase state. Ignore client-supplied buyer IDs. Never let an admin, URL parameter or profile switch impersonate a shopper.
- Create viewer-specific Go view models before invoking templ. For the recipient omit purchase status, purchase IDs, buyer identity, timestamps, counts, actions and metadata entirely. Apply the same rule to feed, wishlist, detail, search, exports, direct endpoints, notification jobs, email, WhatsApp, audit UI and administrative views. Never send a hidden field, CSS class or serialized object containing a secret.
- Keep purchases separate from wishes. Marking or undoing cannot change the wish timestamp, feed order, pagination, visible counters, conditional response headers or recipient-facing errors. Never send a purchase notification to the recipient. Use private, no-store responses for authenticated content. Do not expose a purchaser’s identity to other shoppers.
- Exactly one active purchase per wish. In a GORM transaction, verify eligibility and the live item, lock as appropriate, and insert using a unique wish key. Repeated submission by the same buyer succeeds idempotently. For a competing buyer return localized “Already purchased” without overwriting the first buyer. Only the buyer can undo, with a conditional delete scoped to buyer and wish. Reload current state after a stale action.
- For managed profiles, a controller who can inspect both buyer and recipient accounts can spoil the surprise. Default to suppressing purchase information across all profiles controlled by the recipient’s account and prohibit buying for those profiles. Do not activate shared-profile shopping until cross-profile tests pass.
- **Default for removal**: immediately revoke group access. Keep completed purchase markers anonymous to prevent duplicates. Define a recovery process for abandoned markers that never reveals them to the recipient. Do not expose a general-purpose admin purchase browser.

## Required implementation stack

| Layer | Choice |
| --- | --- |
| Server | Go, standard net/http routing, templ HTML components, one deployable binary |
| UI | Tailwind CSS compiled at build time using the standalone CLI. Native HTML and CSS. Zero client-side JavaScript, including HTMX, Alpine, analytics and runtime Tailwind |
| Data | GORM (gorm.io/gorm), gorm.io/driver/postgres in production, github.com/ncruces/go-sqlite3/gormlite for local development and isolated tests |
| Sessions | [github.com/wader/gormstore/v2](https://pkg.go.dev/github.com/wader/gormstore/v2) with Gorilla sessions, database-backed sessions and signed cookies |
| Logs | Go log/slog and [github.com/orandin/slog-gorm](https://pkg.go.dev/github.com/orandin/slog-gorm) using the application handler |
| Monitoring | [gorm.io/plugin/prometheus](https://pkg.go.dev/gorm.io/plugin/prometheus) plus application metrics on an internal endpoint |
| Translations | [github.com/nicksnyder/go-i18n/v2/i18n](https://github.com/nicksnyder/go-i18n) and golang.org/x/text/language |
| Delivery | WhatsApp OTP through a provider interface, optional email fallback, GORM transactional outbox and in-process worker. Tigris for optional uploads |

Pin compatible versions in go.mod and build tooling. Commit go.sum. No Node.js runtime, Redis, dedicated queue or separate frontend service required. Do not substitute a JavaScript framework, different ORM, SQLite production database or browser-only state.

### Suggested structure and request flow

- cmd/server owns startup, configuration, signal handling, worker shutdown and HTTP listeners.
- internal/auth, groups, wishes, purchases and notifications own their respective policies. Put the viewer projection in a shared service used by every renderer and export.
- internal/store owns GORM connections and dialect-specific migrations. internal/web owns middleware, handlers and templ components. internal/i18n owns message definitions, active catalogs and locale middleware.
- Embed compiled CSS, icons, illustrations and translation files with go:embed. Generate templ components and CSS before building. Include templ sources in Tailwind scanning and avoid computed class names that vanish in production.
- Use ordinary links for GET, forms for state-changing POSTs, CSRF protection, flash messages and 303 redirects after success. Use native details/summary for comments. Keep the request editor usable as a dedicated page. Use server time for relative dates and ordinary links for pagination.
- Provide semantic landmarks, visible keyboard focus, labels, screen-reader names, adequate contrast, reduced-motion support and large touch targets. Test without JavaScript. A service worker, browser push and passkeys are outside the current zero-JS scope.

| Suggested routes | Behaviour |
| --- | --- |
| GET /, GET /groups/{group}/events/{event} | Select authorized group and render personalized feed |
| GET /join/{token}, POST /join, POST /events/{event}/rsvp | Review invitation and explicitly join or RSVP |
| POST /auth/start, POST /auth/verify, POST /logout | Passwordless flow and session rotation |
| GET /wishlist, GET /events/{event}/members/{member}/wishlist | Own or permitted event wishlist |
| GET /events/{event}/wishes/new, POST /events/{event}/wishes | Request editor and creation |
| POST /wishes/{wish}/edit, POST /wishes/{wish}/withdraw | Author operations |
| POST /wishes/{wish}/purchase, POST /wishes/{wish}/undo | Shopper operations, scoped through wish → event → group |
| POST /wishes/{wish}/comments, POST /wishes/{wish}/heart | Visible social interactions |
| POST /preferences, GET /purchases | Language and theme settings, current buyer’s purchases |

### Authentication and notification delivery

- Primary flow is phone number → WhatsApp one-time code → verified identity → profile → intended invitation. Use country selector and E.164 normalization, including Canada and Brazil. Provide a six-digit code input with autocomplete="one-time-code", paste support, expiry, resend cooldown and localized errors. Support optional verified email magic links and controlled recovery. Never merge accounts solely by name.
- Prototype provider onboarding early. Twilio Verify is a suggested first adapter. Meta Cloud API is an alternative. Verify current sender eligibility, business onboarding, authentication templates, supported languages and delivery restrictions before promising live delivery. Test real delivery only with authorized test numbers. Keep manual WhatsApp sharing independent of automated delivery.
- Rotate sessions at sign-in, expire after 90 days by default, set Secure in production, HttpOnly and SameSite=Lax, use managed high-entropy key pairs, support rotation, session revocation and periodic expired-session cleanup. Inspect the store’s migration and session ID behaviour before production. Do not presume the library hashes server-side IDs. Add a revocable hashed session reference if needed.
- Rate-limit verification sends and attempts per identity and IP. Use single-use challenges, CSRF protection and generic failure responses. Never log OTPs, invite tokens, cookies, phone numbers or SQL bind values. Avoid raw paths with secrets in access logs.
- Write outbox jobs in the same transaction as the change. Use deduplication keys, retries with backoff and failure tracking. Recheck access, consent and locale when sending. Separate authentication from optional WhatsApp, email and in-app reminders. Support invitation, RSVP, wishlist, upcoming holiday, anonymous reply and cancellation notifications as features land. No purchase broadcast or draw notifications.
- Later anonymous Q&A can let an eligible shopper ask the wish owner about sizes or preferences without naming the shopper or indicating a purchase. Use a separate private thread, not feed comments. For mailed gifts, request explicit address-sharing consent and authorize access narrowly. Never publish an address in the feed.

### Internationalization and themes

- Deliver complete en-CA and pt-BR at every milestone. Use natural Brazilian Portuguese and get a native-speaker review. Preserve user-authored content. Provide the language switch before login and in the app. Use explicit selection, stored preference, cookie, Accept-Language, then en-CA in descending order.
- Initialize one shared go-i18n bundle with Canadian English as default, register a TOML decoder, load embedded active.en-CA.toml and active.pt-BR.toml and create one localizer per request. Pass via context to templ. Define extractable i18n.Message literals in Go. Use named interpolation and plural forms. Avoid sentence fragments.
- Cover buttons, errors, validation, empty states, accessibility, metadata, authentication, invitations, notification templates, help, privacy and consent. Do not expose raw database errors. Render one locale per response with lang and appropriate direction. Use CSS logical properties for future RTL support.
- Use server-side localized dates, numbers, relative time and CAD formatting. Example values are “CA$35.00” and “CA$ 35,00”. Use IANA zones, preserve all-day dates across zones and never infer currency from locale.
- Support system, light and dark settings. Follow prefers-color-scheme by default. Persist explicit choice in the account or a preference cookie through a form. Style the banner, controls, focus, dialogs, errors and all states in both palettes.
- Provide make i18n-extract, make i18n-merge and make i18n-check using the pinned goi18n CLI. CI fails on missing or stale messages, malformed TOML, invalid placeholders or incomplete plural coverage.

## Storage and operations

Suggested relational model. Use Go-generated UUIDs, explicit foreign keys, composite uniqueness, UTC instants and PostgreSQL TIMESTAMPTZ, DATE for calendar days, integer cents and ISO currency codes. Keep the core model portable. Enable SQLite foreign keys on every connection. Use isolated temporary database files per test. Use AutoMigrate for development and tests, reviewed versioned migrations for production including session tables.

| Tables | Important fields and invariants |
| --- | --- |
| users, identities, sessions, profiles | User preferences, verified provider and unique normalized identity, session revocation, profile controller |
| groups, group_members, invitations | Unique group/profile pair, role, status, token digest, expiry, use limits and revocation |
| events, participants | Group scope, event date, zone, budget, status, unique event/profile pair and RSVP |
| wishes | Event and owner, title, nullable price_cents, currency default CAD, URL, notes, optional image, visibility, created/edited/withdrawn times. Require owner participation in this event |
| posts, comments, hearts | One feed post per published wish, comments by profile, unique heart per post/profile. Index event and descending creation time plus ID for stable paging |
| purchases | One live row keyed by wish_id, buyer and timestamp. Enforce participant scope and prevent self-buying. Composite foreign keys can bind wish and buyer to the same event. An explicit owner column constrained against the wish allows a buyer ≠ owner check |
| outbox, notification_preferences, audit_events | Delivery status, retry schedule, deduplication, per-channel opt-in, administrative events with no gift secrets |

Do not rely on a read-before-write check for purchase exclusivity. Treat a database uniqueness conflict as an expected application outcome. Test concurrent writes on PostgreSQL. SQLite locking differs. Avoid GORM soft deletion on a unique live purchase key unless re-purchase after undo is explicitly supported.

Use structured JSON logs in production and readable text locally. Attach a request ID and slow-query diagnostics. Check actual emitted GORM errors for interpolated values and suppress SQL traces if necessary. Expose pool statistics, HTTP latency and counts, auth attempts, wish creation, purchase conflicts, outbox backlog and delivery failures. Use bounded route names and outcome labels only. Exclude user, group, wish and phone identifiers. Keep metrics internal. Implement health and readiness checks, private database backups, restore testing, retention and deletion policies. Review Canadian and Brazilian privacy obligations before wider public use.

### Development contract

A fresh checkout should run locally with Go and no provider accounts or running database server. Document pinned build prerequisites and provide a make dev target that prepares generated assets. Support go run ./cmd/server once generated assets are present. Default local configuration:

```dotenv
APP_ENV=development
DATABASE_DRIVER=sqlite
DATABASE_DSN=amigo.db
AUTH_PROVIDER=development
NOTIFICATION_PROVIDER=development
DEFAULT_LOCALE=en-CA
DEFAULT_CURRENCY=CAD
LOG_FORMAT=text
LOG_LEVEL=debug
```

Provide a local-only OTP inbox and sample fixtures matching the mockup. Production must fail closed if configured with development authentication, a development inbox, missing secrets or the wrong database. Document PostgreSQL DSN, base URL, secure cookie keys, WhatsApp credentials, optional email and Tigris settings, internal metrics binding and migration commands. Do not commit secrets. Use a single container and graceful shutdown. Apply a restrictive CSP including script-src 'none', form-action 'self', frame-ancestors 'none', base-uri 'none' and object-src 'none'. Serve compiled styles locally.

## Implementation order and verification

1. **Foundation** — scaffold Go, templ, Tailwind, GORM dialects, sessions, locale middleware, themes, logs, metrics, CI and development inbox. Render the shell in both languages. Spike WhatsApp onboarding separately.
2. **Private group** — sign in, accept an invite, select a profile and event, RSVP and exercise membership revocation. Add fixtures and event administration.
3. **Registry** — build the form, wishlists, feed, comments and hearts. Implement purchase projection, atomic purchase and undo together. Prioritize secrecy tests before polishing the UI.
4. **Release** — verify the provider, localization, accessibility, migrations, backups, concurrency, account recovery and cross-group isolation. Record screenshots, commands run, remaining limitations and deployment steps.
5. **Follow-up** — add the family features above incrementally. Re-run the recipient privacy suite for every new output channel.

### Acceptance checklist

- [ ] From a fresh local database, Xe, Marina and Lucas can join via invitations in separate sessions. Expired or revoked links fail. Duplicate joins do not create duplicate profiles or memberships.
- [ ] Marina posts a mug with title, CAD price, URL and notes. A single wish appears in both places. A wishlist-only book stays off the feed. Empty price, zero price, comma decimals, accents and invalid links are tested.
- [ ] Xe buys the mug. Only Xe can undo. Lucas sees a generic purchased label. Marina’s views before and after are equivalent, including wish order, timestamps, actions and source. Normalize only genuinely volatile values such as CSRF tokens in comparisons.
- [ ] Try direct routes as the requester, admin requester, unrelated group, removed member and unauthenticated visitor. Verify no state-dependent failures, purchase fields, cached responses, notifications, exports or logs reveal the surprise. Verify denied writes leave data unchanged.
- [ ] Race two buyers against one wish in PostgreSQL. Exactly one wins. Test duplicate POST, stale undo, undo then re-purchase, owner edits and withdrawal. A stale undo cannot delete another buyer’s purchase.
- [ ] Switching to pt-BR changes the interface and notifications, preserves CAD and leaves user text intact. Verify singular/plural, dates across Ottawa and São Paulo, long labels and locale fallback.
- [ ] Verify keyboard-only navigation, screen-reader labels, narrow phones, desktop, automatic dark mode and both manual themes with JavaScript disabled. Compare against the supplied mockup. No preview switcher or draw UI exists.
- [ ] Run Go table-driven tests, go test ./..., go test -race ./..., localization checks, a clean PostgreSQL migration and PostgreSQL integration tests. Verify release builds contain embedded assets and no development inbox. Document what was actually run.

## Deliverables from the implementing agent

Return the working source, generated-asset workflow, migrations, tests, sample environment without secrets, setup and deployment README, fixtures and a concise verification report. Clearly flag any untested live provider integration. Do not send invitations to real family members during development.
