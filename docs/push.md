# APNs push notifications

Use the [push plugin](mobile/plugins.md#official-plugins) on phones to register
for notifications. This fork also provides `github.com/egoist/mygo/push/apns`
for desktop apps and servers that send them. Keep the provider key on the sender.

## Configure a project

Import `github.com/egoist/mygo/plugins/push` in the phone app. On iOS, enable
Push Notifications for its App ID and use a provisioning profile containing
`aps-environment`. The CLI checks the plugin's entitlement against the profile
when signing. See [Building and publishing for phones](mobile/building.md).

## Import the sender key once

On the sender host, call `apns.ImportProvider` with the contents of your APNs
`.p8` file and a private data directory. For `mygo.App.PushProvider()`, use
the directory returned by `mygo.App.Path(mygo.PathUserData)`. A standalone
sender can choose its own directory and pass it to `apns.OpenProvider`.

```go
key, err := os.ReadFile(keyPath)
if err != nil {
    return err
}
return apns.ImportProvider(dir, apns.ProviderConfig{
    TeamID: teamID, KeyID: keyID, Topic: bundleID,
    Environment: apns.Sandbox,
}, key)
```

Use the mobile app's bundle identifier for `Topic`. Set `Environment` to
`apns.Production` for production tokens. The current CLI has no `mygo push`
subcommands.

On macOS the importer saves the key in the login Keychain under
`<bundle-id>.apns` with the key ID as the account. On Linux it writes an
owner-only file. On Windows or a host with its own secret manager, supply
credentials directly to `apns.New`.

The importer writes provider metadata to `push-config.json` in the chosen
directory. The metadata contains no private key bytes.

## Send from a desktop or server

In a packaged MyGo application, the user-data directory and bundle identity
are already known:

```go
provider, err := mygo.App.PushProvider()
if err != nil {
    return err
}
_, err = provider.Send(ctx, apns.Notification{
    DeviceToken: token,
    Payload: apns.Payload{
        ID: "message-42", Title: "New message", Body: "Tap to open",
        Data: map[string]string{"item": "42"},
    },
})
return err
```

Imports are `github.com/egoist/mygo` and `github.com/egoist/mygo/push/apns`.
No `App.Run` or native event loop is needed for the sender. Retain the provider
instead of recreating it for every message. Topic comes from imported metadata;
a different explicitly supplied Topic is rejected. `App.PushProvider` also
checks it against the packaged application's identifier (allowing the desktop
development app's `.dev` suffix for the same mobile topic). It respects
`App.SetPath(mygo.PathUserData, dir)`.

For a plain Go server, or an app with an existing private data directory:

```go
provider, err := apns.OpenProvider("/private/sender-data")
```

`provider.Reload()` picks up changed metadata or a rotated key. Unchanged
credentials retain their JWT and HTTP/2 connections. A failed reload disables
sending until a successful reload. Reload cannot switch the provider to another
application; open a separate provider for that application. Neither constructor
starts a background worker or sends a test message.

## Manage Live Activity subscriptions

`apns.ActivityManager` is an independent Go building block for server-side
ActivityKit updates. It uses only the standard library and does not import the
MyGo application or graphics runtime. Its constructor starts no workers or
polling timers. Feed it registrations from your authenticated endpoint, then
publish when your application has new state or wants to refresh a stale date:

```go
manager, err := apns.NewActivityManager(provider, apns.ActivityManagerOptions{
    MaxActivities: 32,
})
if err != nil {
    return err
}
err = manager.Register(apns.ActivityRegistration{
    ID: "device-42/activity-7", DeviceToken: activityKitToken,
    ResourceID: "delivery-42",
})
if err != nil {
    return err
}
for _, target := range manager.Targets() {
    state, ended := deliveryState(target.ResourceID) // application-owned data
    content, err := json.Marshal(state) // matches the widget's Codable state
    if err != nil {
        return err
    }
    if err := manager.Publish(ctx, target, apns.ActivityUpdate{
        ContentState: content, End: ended,
    }); err != nil && !errors.Is(err, apns.ErrActivityChanged) {
        return err
    }
}
```

Keep one manager per application/provider. Registration IDs and resource IDs
are opaque application strings; the manager never places them in a payload.
`Targets` exposes routing IDs and an opaque registration version, not tokens.
Always pass that snapshot to `Publish`: if a token or resource was replaced
during a state read, an old snapshot returns `ErrActivityChanged` without
sending. A late response from an already-running request cannot delete or
acknowledge a replacement registration.

Repeated identical content is suppressed. `RefreshInterval` defaults to one
minute, so a later call to `Publish` may refresh an unchanged activity. If the
content includes volatile fields such as a display timestamp, supply a stable
`DeduplicationKey` describing its logical state. End events are always distinct
from updates. Concurrent publications to the same registration are serialized,
and waiting for a previous send respects context cancellation.

Defaults are 256 registrations, an eight-hour registration lifetime, a
two-minute stale date/delivery expiration, a ten-minute dismissal delay for end
events, and an eight-second send timeout. Set these explicitly in
`ActivityManagerOptions` for another application policy. A repeated registration
keeps its original expiry and receipt; token/resource changes create a fresh
registration. Expired entries are pruned by registration, target lookup and
publication. `Remove(id)` unregisters without sending an end event.

Successful end events remove the registration. Permanent APNs token failures
also remove it, except an `Unregistered` response older than the latest token
registration. Transient and transport failures retain it for an application
retry; failed sends never suppress later updates. The manager has no persistent
storage and never starts, resumes or polls application work. The application
owns endpoint authentication, device/resource authorization, when to submit
updates, and the content shown by its widget.

## Register and receive on iOS

Call `push.Register(ctx)` off the main goroutine once the app is ready. It
asks for notification permission and returns the current token. Send that
token to your authenticated subscription endpoint on each launch. Register
`push.OnToken` for changes as well. The plugin remembers the last token across
launches, so an unchanged token produces no event. If both paths report the
same token, keep a single subscription.

Use `push.OnMessage` for incoming messages and `push.OnOpened` for taps. Both
callbacks receive JSON on the main thread. Register the tap handler early and
defer navigation until the app has loaded the user's data. This fork also
offers `push.SetPresentation` on iOS to decide whether to show a notification
while the app is in the foreground.

## Android

The push plugin uses Firebase Cloud Messaging. Call
`push.Configure(ctx, push.Firebase{...})` with the project's Firebase values
before `push.Register(ctx)`. Use `push.OnToken`, `push.OnMessage` and
`push.OnOpened` for changes, messages and taps. Send Android notifications
through Firebase.

## Production and checks

Match the sender environment to the signed app's `aps-environment`.
Development profiles use the sandbox. TestFlight and App Store builds use
production. Use separate data directories and `apns.OpenProvider` instances
when running both environments.

`apns.OpenProvider` verifies local metadata and credential loading without
contacting APNs. Test permission and registration, foreground presentation,
background receipt and taps after termination on a device. APNs acceptance
alone cannot confirm delivery. Inspect `*apns.Error` for provider failures.
Remove an unregistered token only if it has not been refreshed since the
error timestamp.

Apple references: [device registration](https://developer.apple.com/documentation/usernotifications/registering-your-app-with-apns),
[token authentication](https://developer.apple.com/documentation/usernotifications/establishing-a-token-based-connection-to-apns),
and [APNs environments](https://developer.apple.com/documentation/bundleresources/entitlements/aps-environment).
