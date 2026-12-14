package httpkit

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"html/template"
	"net/http"
	"sync"

	"github.com/marsolab/servekit/ctxkit"
	"github.com/marsolab/servekit/errkit"
)

var (
	// errHTTPResponderInit is a guard to set the HTTPErrorResponder only once to avoid
	// accidentally reassigned errHTTPResponder which is used by default.
	errHTTPResponderInit sync.Once

	// errHTTPResponder represents the default implementation of HTTPErrorResponder func.
	errHTTPResponder HTTPErrorResponder = func(w http.ResponseWriter, err error, options ...ResponseOption) {
		o := NewResponseOptions(w, options...)

		if o.reportError {
			errkit.Report(err)
		}

		var statusCode int

		switch {
		case errors.Is(err, errkit.ErrAlreadyExists):
			statusCode = http.StatusConflict

		case errors.Is(err, errkit.ErrNotFound):
			statusCode = http.StatusNotFound

		case errors.Is(err, errkit.ErrUnauthenticated):
			statusCode = http.StatusUnauthorized

		case errors.Is(err, errkit.ErrUnauthorized):
			statusCode = http.StatusForbidden

		case errors.Is(err, errkit.ErrInvalidArgument):
			statusCode = http.StatusBadRequest

		case errors.Is(err, errkit.ErrUnavailable):
			statusCode = http.StatusServiceUnavailable

		default:
			statusCode = http.StatusInternalServerError
		}

		if o.statusCode != 0 {
			statusCode = o.statusCode
		}

		http.Error(w, http.StatusText(statusCode), statusCode)
	}

	// htmlTemplaterInit is a guard to set the HTMLTemplateProvider only once to avoid
	// accidentally reassigned htmlTemplater which is used by default.
	htmlTemplaterInit sync.Once

	// htmlTemplater represents the default implementation of HTMLTemplateProvider.
	htmlTemplater HTMLTemplateProvider = &noopTemplater{}
)

// SetHTTPErrorResponder sets the given responder as errHTTPResponder.
func SetHTTPErrorResponder(responder HTTPErrorResponder) {
	errHTTPResponderInit.Do(func() { errHTTPResponder = responder })
}

// SetHTMLTemplater sets the given templater as htmlTemplater.
func SetHTMLTemplater(templater HTMLTemplateProvider) {
	htmlTemplaterInit.Do(func() { htmlTemplater = templater })
}

// HTMLTemplateProvider wraps a Template method to render requested HTML template.
type HTMLTemplateProvider interface {
	// Template renders the HTML templates by given name.
	Template(ctx context.Context, name string) (*template.Template, error)
}

// ResponseOption represents a function type that modifies ResponseOptions for an HTTP response.
type ResponseOption func(o *ResponseOptions)

// WithStatus sets the given status code as the statusCode field of the ResponseOptions parameter.
func WithStatus(code int) ResponseOption {
	return func(o *ResponseOptions) {
		o.statusCode = code
	}
}

// WithHeader is an Option function that adds the given key-value pair to the headers of the ResponseOptions.
// The headers are used to modify the headers of an HTTP response.
func WithHeader(key, value string) ResponseOption {
	return func(o *ResponseOptions) {
		if o.headers == nil {
			o.headers = make(http.Header)
		}

		o.headers.Add(key, value)
	}
}

// WithErrorReport is an Option function that will enable error reporting by the
// errkit.ErrorReporter. Used in the default implementation of HTTPErrorResponder.
func WithErrorReport() ResponseOption {
	return func(o *ResponseOptions) {
		o.reportError = true
	}
}

// ResponseOptions represents a set of options for an HTTP response.
type ResponseOptions struct {
	statusCode  int
	headers     http.Header
	reportError bool
}

// NewResponseOptions returns a pointer to a new ResponseOptions object with
// default values and applies the given options to it.
func NewResponseOptions(w http.ResponseWriter, options ...ResponseOption) *ResponseOptions {
	var r ResponseOptions

	for _, option := range options {
		option(&r)
	}

	r.setHeadersToResponse(w)

	return &r
}

// setHeadersToResponse sets the headers of the ResponseOptions to the http.ResponseWriter.
func (o *ResponseOptions) setHeadersToResponse(w http.ResponseWriter) {
	if len(o.headers) > 0 {
		for key, vals := range o.headers {
			for _, v := range vals {
				w.Header().Add(key, v)
			}
		}
	}
}

// HTTPErrorResponder represents a function which should be called to respond with an error on HTTP call.
type HTTPErrorResponder func(w http.ResponseWriter, err error, options ...ResponseOption)

// Status writes an HTTP status to the w http.ResponseWriter.
func Status(w http.ResponseWriter, _ *http.Request, statusCode int, options ...ResponseOption) {
	o := NewResponseOptions(w, options...)

	if o.statusCode == 0 {
		o.statusCode = statusCode
	}

	w.WriteHeader(o.statusCode)
}

// JSON tries to encode v into json representation and write it to response writer.
func JSON(w http.ResponseWriter, r *http.Request, v any, options ...ResponseOption) {
	o := NewResponseOptions(w, options...)

	if o.statusCode == 0 {
		o.statusCode = http.StatusOK
	}

	// Buffer the JSON first to detect encoding errors before writing headers.
	var buf bytes.Buffer

	encoder := jsontext.NewEncoder(&buf, jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true))

	if err := json.MarshalEncode(encoder, v, json.Deterministic(true)); err != nil {
		// Get log hook from the context to set an error which
		// will be logged along with access log line.
		if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
			hook(err)
		}

		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(o.statusCode)

	// Write errors after headers are sent can only be logged, not recovered.
	if _, err := w.Write(buf.Bytes()); err != nil {
		if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
			hook(err)
		}
	}
}

// HTML writes HTML content to the response writer.
func HTML(w http.ResponseWriter, r *http.Request, v []byte, options ...ResponseOption) {
	o := NewResponseOptions(w, options...)

	if o.statusCode == 0 {
		o.statusCode = http.StatusOK
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(o.statusCode)

	// Return if v is empty.
	if len(v) == 0 {
		return
	}

	// Write errors after headers are sent can only be logged, not recovered.
	if _, err := w.Write(v); err != nil {
		if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
			hook(err)
		}
	}
}

// TEXT writes plain text content to the response writer.
func TEXT(w http.ResponseWriter, r *http.Request, v []byte, options ...ResponseOption) {
	o := NewResponseOptions(w, options...)

	if o.statusCode == 0 {
		o.statusCode = http.StatusOK
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(o.statusCode)

	// Return if v is empty.
	if len(v) == 0 {
		return
	}

	// Write errors after headers are sent can only be logged, not recovered.
	if _, err := w.Write(v); err != nil {
		if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
			hook(err)
		}
	}
}

// ErrorHTTP tries to map err to errkit.Error and based on result
// writes standard HTTP error with status statusCode to the response writer.
func ErrorHTTP(w http.ResponseWriter, r *http.Request, err error, options ...ResponseOption) {
	// Get log hook from the context to set an error which
	// will be logged along with access log line.
	if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
		hook(err)
	}

	// Call the default error responder.
	errHTTPResponder(w, err, options...)
}

// TemplateData holds the template name and data for rendering an HTML template.
type TemplateData struct {
	// Name is the template name to look up via HTMLTemplateProvider.
	Name string
	// Data is the data passed to template.Execute.
	Data any
}

// TemplateHTML generates an HTML template response for the given template data.
// It sets the Content-Type header to "text/html; charset=utf-8" and writes the
// response with the specified status code. If the template execution fails, an
// error will be logged and a 500 Internal Server Error response will be sent.
// Additional options can be passed to modify the response using the Option functions.
func TemplateHTML(
	w http.ResponseWriter, r *http.Request, td TemplateData, options ...ResponseOption,
) {
	o := NewResponseOptions(w, options...)

	if o.statusCode == 0 {
		o.statusCode = http.StatusOK
	}

	// Get the template first.
	templ, err := htmlTemplater.Template(r.Context(), td.Name)
	if err != nil {
		if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
			hook(err)
		}

		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)

		return
	}

	// Buffer the template output to detect execution errors before writing headers.
	var buf bytes.Buffer
	if err := templ.Execute(&buf, td.Data); err != nil {
		if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
			hook(err)
		}

		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)

		return
	}

	if o.statusCode == 0 {
		o.statusCode = http.StatusOK
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(o.statusCode)

	// Write errors after headers are sent can only be logged, not recovered.
	if _, err := w.Write(buf.Bytes()); err != nil {
		if hook := ctxkit.GetLogErrHook(r.Context()); hook != nil {
			hook(err)
		}
	}
}

type noopTemplater struct{}

func (*noopTemplater) Template(_ context.Context, _ string) (*template.Template, error) {
	return nil, errors.New("templater has not been initialized")
}
