package environment

type EnvironmentI interface {
	LoadEnv(config any) error
}

type EnvironmentStruct struct {
}

func NewEnvironment() EnvironmentI {
	return EnvironmentStruct{}
}
