package webcomposition

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// ConsumerOwnRowHandler は、B2Cの読み取りを**一つのHTTPハンドラ**にする。
//
// 経路は次の四段で、順序は呼出側が選べない。
//
//  1. tokenの検証（TokenSessionVerifier）— 検証されなければ以後は何も動かない
//  2. Identity Linkの解決（ConsumerRoute）— principal-onlyだけが通る
//  3. 行Scopeの判定（ConsumerOwnsRow）— 本人の行だけが名指される
//  4. 開示（Body）— 名指された行をどう見せるかは #2516 のOwnerである
//
// 2と3の間に「リソース名」を受け渡すため、このハンドラは要求から**一つの固定
// ヘッダ**でリソース識別子を読む。ヘッダー名は配備が固定し、本体やクエリから
// は読まない。本体は消費者の入力であり、Scopeの根拠に使うと、消費者が任意の
// 行を名指せることになる。
//
// このハンドラが決めないこと：
//
//   - 列Scope（Columns）。#1656 のOwnerである。Body がscopeを見て何を見せる
//     かも、開示（#2516）のOwnerである。
//   - 認証・認可。tokenの検証と既存の security.authorize（#1174）の責務である。
//   - Identity Linkの作成。provision.go の決定である。
//
// 拒否は一つの403に畳む。未認証・結び付き無し・他人の行・所有者未記録を区別
// しない。区別すると、tokenが有効だと確認できてしまう。区別は監査にだけ残す。

// ConsumerOwnRowHandler は、一つのリソース行を読む消費者経路である。
type ConsumerOwnRowHandler struct {
	// Verifier authenticates the request and yields the application principal.
	Verifier TokenSessionVerifier
	// Route resolves the consumer link. It is the same route the synthetic
	// handler composes.
	Route ConsumerRoute
	// Rows decides which row this principal may read. A nil value refuses
	// every request: this handler does not invent ownership.
	Rows ConsumerOwnsRow
	// ResourceHeader is the one fixed request header that names the resource
	// row. It must be an exact printable-ASCII header name.
	ResourceHeader string
	// Body writes the allowed response. A nil value refuses every request.
	Body func(w http.ResponseWriter, principal ConsumerPrincipal, scope ConsumerScope) error
	// Audit records one attempt. It must not receive the token.
	Audit func(ConsumerAuditRecord)
}

// Validate は、構成の欠落を起動時に見つける。
func (h ConsumerOwnRowHandler) Validate() error {
	if h.Verifier.HeaderName == "" {
		return errors.New("consumer own-row handler has no token header")
	}
	if h.Verifier.PrincipalID == nil {
		return errors.New("consumer own-row handler has no principal mapping")
	}
	if h.Verifier.Now == nil {
		return errors.New("consumer own-row handler has no clock")
	}
	if h.Route.Store == nil {
		return errors.New("consumer own-row handler has no identity link store")
	}
	if h.Route.Now == nil {
		return errors.New("consumer own-row handler has no route clock")
	}
	if h.Rows.OwnerOf == nil {
		return errors.New("consumer own-row handler has no owner lookup")
	}
	if h.ResourceHeader == "" || indexFuncBadHeaderChar(h.ResourceHeader) {
		return errors.New("consumer own-row handler needs an exact printable-ASCII resource header name")
	}
	if h.Body == nil {
		return errors.New("consumer own-row handler has no body writer")
	}
	return nil
}

func indexFuncBadHeaderChar(name string) bool {
	for _, r := range name {
		if r < '!' || r > '~' {
			return true
		}
	}
	return false
}

// ServeHTTP は、四段をこの順に実行する。
func (h ConsumerOwnRowHandler) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	stage := "rejected"
	reason := "unauthenticated"
	defer func() {
		if h.Audit != nil {
			h.Audit(ConsumerAuditRecord{Stage: stage, Reason: reason})
		}
	}()
	defer func() {
		if recover() != nil {
			stage, reason = "error", "panic"
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	}()

	if err := h.Validate(); err != nil {
		stage, reason = "error", "handler is not fully configured"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// 段1: token。
	principal, err := h.Verifier.VerifySession(request)
	if err != nil {
		reason = "token not verified"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// 段2: Identity Link。
	result, err := h.Route.Read(request.Context(), ConsumerReadRequest{
		External: ExternalSubject{
			ProviderID: principal.ProviderID,
			Issuer:     principal.Issuer,
			Subject:    principal.Subject,
		},
		VerifiedPrincipalID: principal.PrincipalID,
		// 段3はこの下で行うので、RouteのOwnerScopeは使わない。
		OwnerScope: func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
			return ConsumerScope{}, nil
		},
	})
	if err != nil {
		stage, reason = "error", "consumer read could not be decided"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if !result.Linked {
		reason = "no current consumer link"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// リソース名は一つの固定ヘッダから読む。重複は拒否する。先着を黙って
	// 採ると、呼出側の混乱や探りを見逃す。
	values := request.Header.Values(h.ResourceHeader)
	if len(values) != 1 || values[0] == "" {
		reason = "no single resource named"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// 段3: 行Scope。本人の行だけが名指される。
	scope, err := h.Rows.Decide(request.Context(), result.Principal, values[0])
	if err != nil {
		stage, reason = "error", "row scope could not be decided"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	if scope.Rows == nil {
		// 他人の行・所有者未記録の行は、結び付き無しと同じ403になる。
		// 区別すると、その行の存在を確認できてしまう。
		reason = "row is not owned by the consumer"
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	// 段4: 開示。Body は名指された行をどう見せるかを決める。
	if err := h.Body(w, result.Principal, scope); err != nil {
		stage, reason = "error", "consumer body could not be written"
		return
	}
	stage = "completed"
	reason = fmt.Sprintf("consumed row via %s", h.ResourceHeader)
}
