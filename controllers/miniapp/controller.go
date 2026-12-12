// Package miniapp serves the gateway of the Telegram Mini App: the session routes and the guards in front of the
// allowlisted API and the static files.
package miniapp

import (
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"telebrain/controllers/middleware"
	"telebrain/domain/miniapp"

	"github.com/gofiber/fiber/v3"
)

// BodyLimit is the largest request body, in bytes.
const BodyLimit = 64 * 1024

const (
	sessionPerAddress = 10
	sessionInTotal    = 30
	aiPerSession      = 10
	otherPerSession   = 120
	limitWindow       = time.Minute
	// trackedKeys is the most keys a limiter counts at once; the oldest window is dropped beyond it.
	trackedKeys = 1000

	refusedMessage     = "驗證失敗"
	tooManyMessage     = "請求太頻繁，請稍後再試"
	wrongHostMessage   = "網域不符"
	notFoundMessage    = "找不到"
	unsupportedMessage = "只接受 JSON"
	serverErrorBody    = `{"ok":false,"error":"伺服器錯誤"}`

	apiPrefix        = "/mini/api/"
	contentSecurity  = "default-src 'self'; script-src 'self' https://telegram.org; img-src 'self' data: blob:; connect-src 'self'; base-uri 'none'; object-src 'none'; form-action 'none'; frame-ancestors https://web.telegram.org"
	sessionLocalsKey = "miniapp.session"
	tokenLocalsKey   = "miniapp.token"
	maxAddressLength = 64
	loggedBodyBytes  = 500
)

// Options are what the Mini App serves for.
type Options struct {
	// AllowedHost is the host (with its port, when it has one) of the public URL; a request for another host is refused.
	AllowedHost string
}

// Controller is the guards and the session routes of the Mini App listener.
type Controller struct {
	gateway     *miniapp.Gateway
	allowedHost string

	perAddress *limiter
	inTotal    *limiter
	aiRoutes   *limiter
	otherRoute *limiter
}

// NewController creates the controller over a gateway.
func NewController(gateway *miniapp.Gateway, options Options) *Controller {
	return &Controller{
		gateway:     gateway,
		allowedHost: strings.ToLower(strings.TrimSpace(options.AllowedHost)),
		perAddress:  newLimiter(sessionPerAddress),
		inTotal:     newLimiter(sessionInTotal),
		aiRoutes:    newLimiter(aiPerSession),
		otherRoute:  newLimiter(otherPerSession),
	}
}

// Install puts the guards in front of every route of app: the host check, the security headers, the masking of
// server errors and the access log. It must be called before any route is registered.
func (controller *Controller) Install(app *fiber.App) {
	app.Use(controller.guard)
}

// API registers the session routes and the group /mini/api behind the token, and calls register with that group for the
// allowlisted routes. It must be called before the static routes, which also match paths under /mini/.
func (controller *Controller) API(app *fiber.App, register func(router fiber.Router)) {
	app.Post(apiPrefix+"session", controller.limitSession, controller.requireJSON, controller.Session)
	api := app.Group(strings.TrimSuffix(apiPrefix, "/"), controller.requireJSON, controller.authorize, controller.limit)
	api.Post("/session/refresh", controller.Refresh)
	register(api)
}

// NotFound answers every request no route took with 404; it must be registered last.
func (controller *Controller) NotFound(app *fiber.App) {
	app.Use(func(fiber.Ctx) error { return fiber.NewError(http.StatusNotFound, notFoundMessage) })
}

// ErrorHandler answers an error with the console body and masks the detail of a server error.
func (controller *Controller) ErrorHandler(ctx fiber.Ctx, err error) error {
	if answerErr := middleware.ErrorHandler(ctx, err); answerErr != nil {
		return answerErr
	}
	maskServerError(ctx)
	return nil
}

// guard refuses a request for another host, sets the headers of every answer, masks server errors and logs the request.
func (controller *Controller) guard(ctx fiber.Ctx) error {
	setSecurityHeaders(ctx)
	var err error
	if controller.allowedHost != "" && !strings.EqualFold(string(ctx.RequestCtx().Request.Header.Host()), controller.allowedHost) {
		err = fiber.NewError(fiber.StatusMisdirectedRequest, wrongHostMessage)
	} else {
		err = nextRecovered(ctx)
	}
	if err != nil {
		if answerErr := controller.ErrorHandler(ctx, err); answerErr != nil {
			return answerErr
		}
	}
	maskServerError(ctx)
	slog.InfoContext(ctx.Context(), "mini app request", "method", ctx.Method(), "path", ctx.Path(), "status", ctx.Response().StatusCode(), "ip", clientAddress(ctx))
	return nil
}

// nextRecovered runs the rest of the chain; a panic of a handler becomes a server error of this request alone.
func nextRecovered(ctx fiber.Ctx) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.ErrorContext(ctx.Context(), "mini app handler panicked", "panic", recovered, "stack", string(debug.Stack()))
			err = fiber.NewError(fiber.StatusInternalServerError, "panic")
		}
	}()
	return ctx.Next()
}

func setSecurityHeaders(ctx fiber.Ctx) {
	ctx.Set("X-Content-Type-Options", "nosniff")
	ctx.Set("Referrer-Policy", "no-referrer")
	ctx.Set("Content-Security-Policy", contentSecurity)
	if strings.HasPrefix(ctx.Path(), apiPrefix) {
		ctx.Set(fiber.HeaderCacheControl, "no-store")
	}
}

// maskServerError replaces the body of a 5xx answer; the detail goes to the log.
func maskServerError(ctx fiber.Ctx) {
	status := ctx.Response().StatusCode()
	if status < http.StatusInternalServerError {
		return
	}
	detail := ctx.Response().Body()
	if len(detail) > loggedBodyBytes {
		detail = detail[:loggedBodyBytes]
	}
	slog.ErrorContext(ctx.Context(), "mini app server error", "method", ctx.Method(), "path", ctx.Path(), "status", status, "body", string(detail))
	ctx.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
	ctx.Response().SetBodyString(serverErrorBody)
}

// clientAddress is the address the request came from: CF-Connecting-IP, which only the tunnel on this machine sets,
// or the connection address. The result is a copy that stays valid after the request: the strings of a fiber.Ctx point
// into a buffer the next request overwrites.
func clientAddress(ctx fiber.Ctx) string {
	if forwarded := strings.TrimSpace(ctx.Get("CF-Connecting-IP")); forwarded != "" {
		return strings.Clone(forwarded[:min(len(forwarded), maxAddressLength)])
	}
	return strings.Clone(ctx.IP())
}

// requireJSON refuses a body that is not JSON.
func (controller *Controller) requireJSON(ctx fiber.Ctx) error {
	if len(ctx.Body()) == 0 {
		return ctx.Next()
	}
	if kind, _, err := mime.ParseMediaType(ctx.Get(fiber.HeaderContentType)); err != nil || kind != fiber.MIMEApplicationJSON {
		return fiber.NewError(fiber.StatusUnsupportedMediaType, unsupportedMessage)
	}
	return ctx.Next()
}

// limitSession counts a login against its address and against all addresses.
func (controller *Controller) limitSession(ctx fiber.Ctx) error {
	if !controller.perAddress.allow(clientAddress(ctx)) || !controller.inTotal.allow("") {
		return fiber.NewError(fiber.StatusTooManyRequests, tooManyMessage)
	}
	return ctx.Next()
}

// authorize lets a request through when it carries a live token.
func (controller *Controller) authorize(ctx fiber.Ctx) error {
	scheme, token, hasToken := strings.Cut(strings.TrimSpace(ctx.Get(fiber.HeaderAuthorization)), " ")
	if !hasToken || !strings.EqualFold(scheme, "Bearer") {
		return fiber.NewError(fiber.StatusUnauthorized, refusedMessage)
	}
	token = strings.TrimSpace(token)
	sessionID, isValid := controller.gateway.Authorize(token)
	if !isValid {
		return fiber.NewError(fiber.StatusUnauthorized, refusedMessage)
	}
	ctx.Locals(sessionLocalsKey, sessionID)
	ctx.Locals(tokenLocalsKey, token)
	return ctx.Next()
}

// limit counts a request against its login: the routes that start an agent have the lower allowance.
func (controller *Controller) limit(ctx fiber.Ctx) error {
	sessionID, _ := ctx.Locals(sessionLocalsKey).(string)
	allowed := controller.otherRoute
	if isAgentRoute(ctx) {
		allowed = controller.aiRoutes
	}
	if !allowed.allow(sessionID) {
		return fiber.NewError(fiber.StatusTooManyRequests, tooManyMessage)
	}
	return ctx.Next()
}

func isAgentRoute(ctx fiber.Ctx) bool {
	path := ctx.Path()
	return ctx.Method() == fiber.MethodPost && (strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/session/reset") || strings.HasSuffix(path, "/send"))
}

type loginBody struct {
	InitData string `json:"init_data"`
}

type tokenResponse struct {
	OK        bool   `json:"ok"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

func answerToken(ctx fiber.Ctx, token miniapp.Token) error {
	return ctx.JSON(tokenResponse{OK: true, Token: token.Value, ExpiresAt: token.ExpiresAt.UTC().Format(time.RFC3339)})
}

// Session exchanges the init data of Telegram for a token. Every failure answers 401 without saying which check failed.
func (controller *Controller) Session(ctx fiber.Ctx) error {
	var body loginBody
	if err := json.Unmarshal(ctx.Body(), &body); err != nil {
		slog.WarnContext(ctx.Context(), "mini app login refused", "reason", "body is not JSON", "ip", clientAddress(ctx))
		return fiber.NewError(fiber.StatusUnauthorized, refusedMessage)
	}
	token, err := controller.gateway.Login(body.InitData, time.Now())
	if err != nil {
		slog.WarnContext(ctx.Context(), "mini app login refused", "reason", err.Error(), "ip", clientAddress(ctx))
		return fiber.NewError(fiber.StatusUnauthorized, refusedMessage)
	}
	return answerToken(ctx, token)
}

// Refresh exchanges the token of the request for a new one and revokes it.
func (controller *Controller) Refresh(ctx fiber.Ctx) error {
	current, _ := ctx.Locals(tokenLocalsKey).(string)
	token, err := controller.gateway.Refresh(current)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, refusedMessage)
	}
	return answerToken(ctx, token)
}
