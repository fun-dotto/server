// Package auth は App API の認証（Firebase App Check と Firebase Authentication）を行う。
package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"connectrpc.com/connect"
	"firebase.google.com/go/v4/appcheck"
	"firebase.google.com/go/v4/auth"

	"github.com/fun-dotto/server/gen/app/v1/appv1connect"
	"github.com/fun-dotto/server/internal/shared/cfaccess"
)

const (
	appCheckHeader      = "X-Firebase-AppCheck"
	authorizationHeader = "Authorization"
	// serviceAuthHeader は Web などのサービスが Google の ID トークンを付与するヘッダー。
	// Authorization はユーザーの Firebase ID トークンに使うため別のヘッダーにする。
	serviceAuthHeader = "X-Service-Authorization"
)

// AppCheckVerifier は App Check トークンを検証する。
type AppCheckVerifier interface {
	VerifyToken(token string) error
}

// CFAccessVerifier は Cloudflare Access の JWT を検証する。
type CFAccessVerifier interface {
	Verify(ctx context.Context, token string) error
}

// ServiceVerifier は呼び出し元サービスの Google ID トークンを検証する。
type ServiceVerifier interface {
	Verify(ctx context.Context, token string) error
}

// IDTokenVerifier は Firebase ID トークンを検証し、ユーザーを返す。
type IDTokenVerifier interface {
	VerifyIDToken(ctx context.Context, idToken string) (User, error)
}

// User は認証済みのユーザー。
type User struct {
	ID    string
	Email string
}

// userRequiredProcedures はログイン中のユーザーを必要とする RPC。
var userRequiredProcedures = map[string]bool{
	appv1connect.CancelledClassServiceListCancelledClassesProcedure:            true,
	appv1connect.CourseRegistrationServiceListCourseRegistrationsProcedure:     true,
	appv1connect.CourseRegistrationServiceCreateCourseRegistrationProcedure:    true,
	appv1connect.CourseRegistrationServiceDeleteCourseRegistrationProcedure:    true,
	appv1connect.FcmTokenServiceRegisterFcmTokenProcedure:                      true,
	appv1connect.MakeupClassServiceListMakeupClassesProcedure:                  true,
	appv1connect.PersonalCalendarItemServiceListPersonalCalendarItemsProcedure: true,
	appv1connect.ReservationServiceListReservationsProcedure:                   true,
	appv1connect.RoomChangeServiceListRoomChangesProcedure:                     true,
	appv1connect.UserServiceGetUserProcedure:                                   true,
	appv1connect.UserServiceUpdateUserProcedure:                                true,
}

// userOptionalProcedures はログインしていなくても使え、ログイン中であればユーザーを参照する RPC。
// ログイン状態で結果の並び順が変わるだけなので、ID トークンが不正でも未ログインとして処理を続ける。
var userOptionalProcedures = map[string]bool{
	appv1connect.SubjectServiceListSubjectsProcedure:             true,
	appv1connect.TimetableItemServiceListTimetableItemsProcedure: true,
}

// RequiresUser は RPC がログイン中のユーザーを必要とするかを返す。
func RequiresUser(procedure string) bool {
	return userRequiredProcedures[procedure]
}

// acceptsUser は RPC がログイン任意で、ログイン中であればユーザーを参照するかを返す。
func acceptsUser(procedure string) bool {
	return userOptionalProcedures[procedure]
}

// NewInterceptor はすべての RPC で App Check トークンを検証し、
// ユーザーを必要とする RPC では ID トークンを検証してユーザーを context に格納する Interceptor を返す。
// ログイン任意の RPC では、ID トークンが有効な場合だけユーザーを context に格納する。
// 有効な Cloudflare Access の JWT、または許可されたサービスの Google ID トークンを持つリクエストは
// App Check の検証を省略する。
func NewInterceptor(appCheck AppCheckVerifier, cfAccess CFAccessVerifier, service ServiceVerifier, idToken IDTokenVerifier) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if !verifyService(ctx, service, req.Header()) && !verifyCFAccess(ctx, cfAccess, req.Header()) {
				if err := verifyAppCheck(appCheck, req.Header()); err != nil {
					return nil, err
				}
			}
			procedure := req.Spec().Procedure
			switch {
			case RequiresUser(procedure):
				user, err := verifyUser(ctx, idToken, req.Header())
				if err != nil {
					return nil, err
				}
				ctx = WithUser(ctx, user)
			case acceptsUser(procedure):
				if user, ok := verifyOptionalUser(ctx, idToken, req.Header(), procedure); ok {
					ctx = WithUser(ctx, user)
				}
			}
			return next(ctx, req)
		}
	}
}

// verifyCFAccess は Cloudflare Access の JWT が有効かを返す。JWT がない、または不正な場合は false を返す。
// v が nil（Cloudflare Access を使わない環境）の場合は常に false を返す。
func verifyCFAccess(ctx context.Context, v CFAccessVerifier, h http.Header) bool {
	token := h.Get(cfaccess.JWTHeader)
	if v == nil || token == "" {
		return false
	}
	if err := v.Verify(ctx, token); err != nil {
		slog.WarnContext(ctx, "cloudflare access jwt verification failed", "error", err)
		return false
	}
	return true
}

// verifyService は呼び出し元サービスの Google ID トークンが有効かを返す。トークンがない、または不正な場合は false を返す。
func verifyService(ctx context.Context, v ServiceVerifier, h http.Header) bool {
	token, ok := strings.CutPrefix(h.Get(serviceAuthHeader), "Bearer ")
	if !ok || token == "" {
		return false
	}
	if err := v.Verify(ctx, token); err != nil {
		slog.WarnContext(ctx, "service id token verification failed", "error", err)
		return false
	}
	return true
}

func verifyAppCheck(v AppCheckVerifier, h http.Header) error {
	token := strings.TrimPrefix(h.Get(appCheckHeader), "Bearer ")
	if token == "" {
		return unauthenticated("APP_CHECK_TOKEN_MISSING", appCheckHeader+" header is required")
	}
	if err := v.VerifyToken(token); err != nil {
		if errors.Is(err, ErrAppIDNotAllowed) {
			return unauthenticated("APP_CHECK_APP_ID_NOT_ALLOWED", "app check token is from an app that is not allowed")
		}
		return unauthenticated("APP_CHECK_TOKEN_INVALID", appCheckHeader+" header value is invalid")
	}
	return nil
}

func verifyUser(ctx context.Context, v IDTokenVerifier, h http.Header) (User, error) {
	authorization := h.Get(authorizationHeader)
	token, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok || token == "" {
		return User{}, unauthenticated("ID_TOKEN_MISSING", "Authorization header with a Bearer ID token is required")
	}
	user, err := v.VerifyIDToken(ctx, token)
	if err != nil {
		return User{}, unauthenticated("ID_TOKEN_INVALID", "ID token is invalid or expired")
	}
	return user, nil
}

// verifyOptionalUser は Authorization ヘッダーがあれば ID トークンを検証してユーザーを返す。
// ヘッダーがない、またはトークンが不正な場合は false を返す。
// ログにはトークンやユーザー ID を含めない（検証エラーにもトークン由来の値が入りうるため err も出さない）。
func verifyOptionalUser(ctx context.Context, v IDTokenVerifier, h http.Header, procedure string) (User, bool) {
	authorization := h.Get(authorizationHeader)
	if authorization == "" {
		return User{}, false
	}
	token, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok || token == "" {
		slog.WarnContext(ctx, "optional id token is malformed; continuing as anonymous", "procedure", procedure)
		return User{}, false
	}
	user, err := v.VerifyIDToken(ctx, token)
	if err != nil {
		slog.WarnContext(ctx, "optional id token verification failed; continuing as anonymous", "procedure", procedure)
		return User{}, false
	}
	return user, true
}

type userKey struct{}

// WithUser はユーザーを context に格納する。
func WithUser(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, userKey{}, user)
}

// UserFromContext は context からユーザーを取り出す。
func UserFromContext(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userKey{}).(User)
	return user, ok && user.ID != ""
}

func unauthenticated(reason, message string) error {
	return errorDomain.New(connect.CodeUnauthenticated, reason, message, nil)
}

// ErrAppIDNotAllowed は App Check トークンが許可されていないアプリのものであることを表す。
var ErrAppIDNotAllowed = errors.New("app id is not allowed")

// FirebaseAppCheckVerifier は Firebase App Check のクライアントでトークンを検証し、
// AllowedAppIDs が空でない場合はトークンの発行元アプリが許可リストに含まれるかも確認する。
type FirebaseAppCheckVerifier struct {
	Client        *appcheck.Client
	AllowedAppIDs map[string]bool
}

// VerifyToken は App Check トークンを検証する。
func (v FirebaseAppCheckVerifier) VerifyToken(token string) error {
	if v.Client == nil {
		return errors.New("app check client is not configured")
	}
	decoded, err := v.Client.VerifyToken(token)
	if err != nil {
		return err
	}
	if len(v.AllowedAppIDs) > 0 && !v.AllowedAppIDs[decoded.AppID] {
		return ErrAppIDNotAllowed
	}
	return nil
}

// FirebaseIDTokenVerifier は Firebase Authentication のクライアントで ID トークンを検証する。
type FirebaseIDTokenVerifier struct {
	Client *auth.Client
}

// VerifyIDToken は ID トークンを検証する。
func (v FirebaseIDTokenVerifier) VerifyIDToken(ctx context.Context, idToken string) (User, error) {
	if v.Client == nil {
		return User{}, errors.New("auth client is not configured")
	}
	token, err := v.Client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return User{}, err
	}
	user := User{ID: token.UID}
	if email, ok := token.Claims["email"].(string); ok {
		user.Email = email
	}
	return user, nil
}

// AppCheckTokenVerifierFunc は関数を AppCheckVerifier として扱う。
type AppCheckTokenVerifierFunc func(token string) error

// VerifyToken は App Check トークンを検証する。
func (f AppCheckTokenVerifierFunc) VerifyToken(token string) error { return f(token) }
