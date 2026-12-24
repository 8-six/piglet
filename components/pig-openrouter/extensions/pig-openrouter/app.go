package pigopenrouter

import (
	"cmp"
	"path/filepath"
	"sync"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/childsession"
	"github.com/8-six/piglin/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/advice"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/page"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// app is the extension's state in one session.
type app struct {
	ext   *sdk.Extension
	path  string // the settings file, "" when unknown
	store *api.Store
	pages settingspage.Announcer
	runs  childsession.Joiner

	rules  sync.Mutex // held from reading or writing the file until its rules are in force; guards unhook
	unhook func()     // stops changing requests, nil while there is no rule

	mu       sync.Mutex // guards the fields below
	settings routing.Settings
	broken   error // why the rules are unknown, which blocks every request to OpenRouter
	client   api.Client
	model    string // the OpenRouter id in use, "" for another provider's model
	name     string // how the model reads
	reply    string // the id of the last reply
	said     map[string]bool
	quota    time.Time // when the figures last published were read
	redraw   func()    // redraws the open screen, nil without one
	models   sdk.ModelRegistry
}

func newApp(e *sdk.Extension) *app {
	a := &app{ext: e, said: map[string]bool{}}

	dir, err := sdk.AgentDir()
	if err == nil && dir != "" {
		a.path = filepath.Join(dir, "pig-openrouter", "settings.json")
	}

	a.store = &api.Store{Source: func() api.Client {
		a.mu.Lock()
		defer a.mu.Unlock()

		return a.client
	}}

	return a
}

// started reads the rules and does no other work.
func (a *app) started(ctx sdk.Context, _ map[string]any) (any, error) {
	if a.path != "" {
		a.pages.Announce(ctx, settingsPage(a.path))
	}

	a.runs.Join(ctx, "pig-openrouter") // a subagent's prompts are under the rules too

	a.mu.Lock()
	a.models = ctx.ModelRegistry()
	a.mu.Unlock()

	a.load(ctx)

	return nil, nil //nolint:nilnil // PiG's handler signature
}

func (a *app) stopped(sdk.Context, map[string]any) (any, error) {
	a.store.Watch(nil)

	return nil, nil //nolint:nilnil // PiG's handler signature
}

// reread runs before a compaction and before a branch is summarized, which no turn comes before.
func (a *app) reread(ctx sdk.Context, _ map[string]any) (any, error) {
	a.load(ctx)

	return nil, nil //nolint:nilnil // PiG's handler signature
}

// used runs when a model is chosen and when a turn starts. A subagent, which nobody watches, reads nothing.
func (a *app) used(ctx sdk.Context, _ map[string]any) (any, error) {
	a.load(ctx)

	if !a.take(ctx) {
		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	if cfg := a.config(); ctx.HasUI() && cfg.Reads() {
		a.store.Watch(func() { a.changed(ctx) })
		a.store.ReadModel(ctx.Model())
		a.store.ReadAccount()

		if rule := cfg.For(ctx.Model()); rule.ZDR != nil && *rule.ZDR {
			a.store.ReadZDR()
		}

		a.changed(ctx) // the figures may be here already
	}

	return nil, nil //nolint:nilnil // PiG's handler signature
}

// take keeps the client and the model in use, and reports whether it is OpenRouter's.
func (a *app) take(ctx sdk.Context) bool {
	var (
		client      api.Client
		model, name string
	)

	if ctx.ModelProvider() == providerID {
		model = ctx.Model()
		name, client = known(ctx.ModelRegistry(), model)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.client, a.model, a.name = client, model, name

	return model != ""
}

// known is how the model with id reads, and the client for its address. The key is the one of that address, so without
// an address there is no key either.
func known(models sdk.ModelRegistry, id string) (string, api.Client) {
	model, err := models.Find(providerID, id)
	base, _ := model["baseUrl"].(string)

	if err != nil || base == "" {
		return id, api.Client{}
	}

	client := api.Client{Base: base}
	if key := models.GetApiKeyForProvider(providerID); key != nil {
		client.Key = *key
	}

	name, _ := model["name"].(string)

	return cmp.Or(name, id), client
}

// load puts the rules of the settings file in force and tells the user when it could not.
func (a *app) load(ctx sdk.Context) {
	if text := a.reload(); text != "" {
		a.say(ctx, text, "error")
	}
}

// reload reads the settings file, starts or stops changing requests, and returns what went wrong. A file that cannot be
// read keeps the last rules. Without any, nobody knows where a prompt must not go, so requests to OpenRouter are
// blocked until it can be read.
func (a *app) reload() string {
	if a.path == "" {
		return ""
	}

	a.rules.Lock()
	defer a.rules.Unlock()

	settings, err := routing.Load(a.path)
	if err == nil {
		a.use(settings)

		return ""
	}

	if last := a.config(); last.Any() {
		return "OpenRouter keeps the last rules: " + err.Error()
	}

	a.mu.Lock()
	a.broken = err
	a.mu.Unlock()

	a.hook(true)

	return blockedText(err)
}

// blockedText is what the user reads in place of a reply.
func blockedText(err error) string {
	return "Requests to OpenRouter are blocked until its rules can be read: " + err.Error()
}

// use makes settings the ones in force. The caller holds rules.
func (a *app) use(settings routing.Settings) {
	a.mu.Lock()
	a.settings, a.broken = settings, nil
	a.mu.Unlock()

	a.hook(settings.Any())
}

// hook starts or stops changing requests. The caller holds rules.
func (a *app) hook(on bool) {
	switch {
	case on && a.unhook == nil:
		a.unhook = a.ext.OnEvent(sdk.EventBeforeProviderRequest, a.route)
	case !on && a.unhook != nil:
		a.unhook()
		a.unhook = nil
	default:
	}
}

func (a *app) config() routing.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.settings
}

func (a *app) blocked() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.broken
}

// changed runs after a value was read: it redraws the open screen, publishes the quota and says what is worth a notice.
func (a *app) changed(ctx sdk.Context) {
	defer func() { _ = recover() }() // the session of ctx may be gone by the time the network answers

	a.mu.Lock()
	redraw, settings, model, name := a.redraw, a.settings, a.model, a.name
	a.mu.Unlock()

	if redraw != nil {
		redraw()
	}

	view := a.store.View(model)
	a.publish(ctx, &view)

	if model == "" || !settings.Warns() {
		return
	}

	rule := page.Effective(&settings, view.Key, model)
	texts := advice.Account(view.Key, view.Credits, settings.Low(), model, time.Now())

	if rule.ZDR == nil || !*rule.ZDR || view.ZDR != nil { // until the list is here nobody is known to break the rule
		texts = append(advice.Routes(name, &rule, routing.Routes(model, &rule, view.Endpoints, view.ZDR)), texts...)
	}

	for _, text := range texts {
		a.say(ctx, text, "warning")
	}
}

// say shows a notice once in a session.
func (a *app) say(ctx sdk.Context, text, level string) {
	a.mu.Lock()
	again := a.said[text]
	a.said[text] = true
	a.mu.Unlock()

	if !again && ctx.HasUI() {
		ctx.Notify(text, level)
	}
}
