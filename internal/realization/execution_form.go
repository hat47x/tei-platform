package realization

// DBExecutionForm states how one Database Contract Query is realized inside a
// provider: an authored native SQL statement, an existing stored procedure, or
// an existing database function.
//
// The form is part of the realization identity, never part of the business
// Query identity. One Contract Query may hold several forms and providers at
// once; a caller selects one explicitly and TEI does not fall back to another
// form when the selected one is absent.
type DBExecutionForm string

const (
	// DBExecutionFormNativeSQL runs a SQL statement that this Workspace
	// authors. The source bytes stay the authority; TEI never regenerates
	// them from a Semantic model.
	DBExecutionFormNativeSQL DBExecutionForm = "native-sql"
	// DBExecutionFormStoredProcedure calls a procedure that already exists in
	// the database. The procedure body is the database's asset, outside the
	// Workspace; the Workspace only binds its inputs and result columns.
	DBExecutionFormStoredProcedure DBExecutionForm = "stored-procedure"
	// DBExecutionFormDatabaseFunction calls a function that already exists in
	// the database, under the same boundary as a stored procedure.
	DBExecutionFormDatabaseFunction DBExecutionForm = "database-function"
)

// DBExecutionForms lists every accepted form once, in declaration order.
var DBExecutionForms = []DBExecutionForm{
	DBExecutionFormNativeSQL,
	DBExecutionFormStoredProcedure,
	DBExecutionFormDatabaseFunction,
}

// Known reports whether the form is one of the accepted forms. The zero value
// is not known; a realization that predates execution forms is the native SQL
// form and is read through EffectiveForm instead of being guessed here.
func (f DBExecutionForm) Known() bool {
	for _, known := range DBExecutionForms {
		if f == known {
			return true
		}
	}
	return false
}

// Callable reports whether the form names an existing database object instead
// of carrying the statement bytes. A callable form keeps its body outside the
// Workspace, so TEI can reuse it but cannot inspect or rewrite it here.
func (f DBExecutionForm) Callable() bool {
	return f == DBExecutionFormStoredProcedure || f == DBExecutionFormDatabaseFunction
}

// AllowsAuthoredSource reports whether the form carries its own statement
// bytes. Only the native SQL form does; a callable form must not also carry a
// source because two authorities for one execution would be ambiguous.
func (f DBExecutionForm) AllowsAuthoredSource() bool {
	return f == DBExecutionFormNativeSQL
}
