package operations

import (
	"strings"
)

// WithCommandBase rewrites every form's target from the operation's own anchor
// (#<operationID>) to the path a deployment serves that operation at.
//
// The generated document names the operation it places; the deployment resolves
// that path to a capability and a Runner. The rewrite changes the address, not
// the meaning: a form target is still not evidence that an endpoint exists, and
// the document keeps that authority limit. With no base the document keeps the
// anchors, which is the one a reader opens without a server.
func WithCommandBase(markup ScreenMarkup, base string) ScreenMarkup {
	base = strings.TrimRight(base, "/")
	if base == "" {
		return markup
	}
	out := markup
	out.Sections = make([]MarkupSection, len(markup.Sections))
	for i, section := range markup.Sections {
		forms := make([]MarkupForm, len(section.Forms))
		copy(forms, section.Forms)
		for j := range forms {
			forms[j].Action = base + "/" + forms[j].OperationID
		}
		section.Forms = forms
		out.Sections[i] = section
	}
	return out
}
