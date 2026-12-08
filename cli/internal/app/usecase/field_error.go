package usecase

const (
	CodeInvalidRequest         = "INVALID_REQUEST"
	CodePathNotFound           = "PATH_NOT_FOUND"
	CodeInvalidProject         = "INVALID_PROJECT"
	CodeConcurrencyAboveLimit  = "CONCURRENCY_ABOVE_LIMIT"
	CodeInvalidParameterName   = "INVALID_PARAMETER_NAME"
	CodeInvalidStateTransition = "INVALID_STATE_TRANSITION"
	CodeNotFound               = "NOT_FOUND"
	CodeExecutionNameTaken     = "EXECUTION_NAME_TAKEN"
	CodeProjectNameTaken       = "PROJECT_NAME_TAKEN"
	CodePresetNameTaken        = "PRESET_NAME_TAKEN"
	CodeProjectRunning         = "PROJECT_RUNNING"
	CodeCommitChanged          = "COMMIT_CHANGED"
	CodeGitFailed              = "GIT_FAILED"
	CodeNotFinished            = "NOT_FINISHED"
	CodeAlreadyFinished        = "ALREADY_FINISHED"
	CodeShuttingDown           = "SHUTTING_DOWN"
	CodeFileTooLarge           = "FILE_TOO_LARGE"
	CodeAttributeNotPatchable  = "ATTRIBUTE_NOT_PATCHABLE"
)

type FieldError struct {
	Field  string `json:"field"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

func InvalidField(field, reason string) FieldError {
	return FieldError{Field: field, Code: CodeInvalidRequest, Reason: reason}
}
