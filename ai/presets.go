package ai

import (
	"maps"
	"slices"
	"strings"
)

// Preset describes a well-known OpenAI-compatible service.
type Preset struct {
	Name    string
	Title   string
	BaseURL string
	// KeyEnv lists environment variables that hold the API key.
	KeyEnv []string
	// AuthStyle overrides the default bearer auth.
	AuthStyle      string
	MaxTokensField string
	// Local services run on the user's machine and need no key.
	Local bool
	// JSONSchema tells whether the service accepts response_format
	// json_schema; JSONMode whether it accepts json_object.
	JSONSchema, JSONMode bool
	// Docs is where to get a key or learn about the service.
	Docs string
	// Models are models the service is known to serve, with the settings
	// it recommends for them.
	Models []ModelInfo
}

// Presets are the services the kit knows by name. Most carry no model
// names, since those change too often: set roles to the models you
// want, or pick them in the admin console.
var presets = []Preset{
	{Name: "openai", Title: "OpenAI", BaseURL: "https://api.openai.com/v1", KeyEnv: []string{"OPENAI_API_KEY"}, MaxTokensField: "max_completion_tokens", JSONSchema: true, JSONMode: true, Docs: "https://platform.openai.com/api-keys"},
	{Name: "openrouter", Title: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", KeyEnv: []string{"OPENROUTER_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://openrouter.ai/keys"},
	{Name: "groq", Title: "Groq", BaseURL: "https://api.groq.com/openai/v1", KeyEnv: []string{"GROQ_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://console.groq.com/keys"},
	{Name: "together", Title: "Together AI", BaseURL: "https://api.together.xyz/v1", KeyEnv: []string{"TOGETHER_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://api.together.ai/settings/api-keys"},
	{Name: "fireworks", Title: "Fireworks AI", BaseURL: "https://api.fireworks.ai/inference/v1", KeyEnv: []string{"FIREWORKS_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://fireworks.ai/account/api-keys"},
	{Name: "deepseek", Title: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", KeyEnv: []string{"DEEPSEEK_API_KEY"}, JSONMode: true, Docs: "https://platform.deepseek.com/api_keys"},
	{Name: "mistral", Title: "Mistral AI", BaseURL: "https://api.mistral.ai/v1", KeyEnv: []string{"MISTRAL_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://console.mistral.ai/api-keys"},
	{Name: "xai", Title: "xAI", BaseURL: "https://api.x.ai/v1", KeyEnv: []string{"XAI_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://console.x.ai"},
	{Name: "cerebras", Title: "Cerebras", BaseURL: "https://api.cerebras.ai/v1", KeyEnv: []string{"CEREBRAS_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://cloud.cerebras.ai"},
	{Name: "perplexity", Title: "Perplexity Sonar", BaseURL: "https://api.perplexity.ai", KeyEnv: []string{"PERPLEXITY_API_KEY", "PPLX_API_KEY"}, JSONSchema: true, Docs: "https://www.perplexity.ai/settings/api"},
	{Name: "gemini", Title: "Google Gemini (OpenAI-compatible endpoint)", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", KeyEnv: []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://aistudio.google.com/apikey"},
	{Name: "nvidia", Title: "NVIDIA NIM", BaseURL: "https://integrate.api.nvidia.com/v1", KeyEnv: []string{"NVIDIA_API_KEY"}, JSONMode: true, Docs: "https://build.nvidia.com"},
	{Name: "dashscope", Title: "Alibaba Cloud Model Studio (DashScope)", BaseURL: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1", KeyEnv: []string{"DASHSCOPE_API_KEY"}, JSONMode: true, Docs: "https://www.alibabacloud.com/help/en/model-studio"},
	{Name: "mittwald", Title: "mittwald AI hosting", BaseURL: "https://llm.aihosting.mittwald.de/v1", KeyEnv: []string{"MITTWALD_LLM_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://developer.mittwald.de/docs/v2/platform/aihosting/",
		Models: knownModels},
	{Name: "azure", Title: "Azure OpenAI", AuthStyle: "api-key", KeyEnv: []string{"AZURE_OPENAI_API_KEY"}, MaxTokensField: "max_completion_tokens", JSONSchema: true, JSONMode: true, Docs: "https://learn.microsoft.com/azure/ai-services/openai/"},
	{Name: "ollama", Title: "Ollama (local)", BaseURL: "http://localhost:11434/v1", Local: true, JSONSchema: true, JSONMode: true, Docs: "https://ollama.com"},
	{Name: "lmstudio", Title: "LM Studio (local)", BaseURL: "http://localhost:1234/v1", Local: true, JSONSchema: true, Docs: "https://lmstudio.ai"},
	{Name: "vllm", Title: "vLLM (self-hosted)", BaseURL: "http://localhost:8000/v1", Local: true, JSONSchema: true, JSONMode: true, Docs: "https://docs.vllm.ai"},
	{Name: "llamacpp", Title: "llama.cpp server (local)", BaseURL: "http://localhost:8080/v1", Local: true, JSONSchema: true, JSONMode: true, Docs: "https://github.com/ggml-org/llama.cpp"},
	{Name: "litellm", Title: "LiteLLM proxy", BaseURL: "http://localhost:4000/v1", KeyEnv: []string{"LITELLM_API_KEY"}, JSONSchema: true, JSONMode: true, Docs: "https://docs.litellm.ai"},
}

// The models mittwald AI hosting serves for chat that the kit knows.
const (
	qwenLarge = "Qwen3.8-27B-NVFP4"
	qwenFast  = "Qwen3.6-35B-A3B-FP8"
)

// knownModels are models the kit has settings for, by exact ID. Whichever
// OpenAI-compatible provider serves one (mittwald, or a vLLM of your own
// under the same name), choosing it applies these settings; configuration
// can override single values. The Qwen pair includes a reasoning model that
// plans and writes, and a fast one with thinking turned off that reads and
// checks. Both take 256k tokens of context; a thinking model's reasoning
// counts against max_tokens, so its output limit is generous.
var knownModels = []ModelInfo{
	{ID: "DeepSeek-V4.1-Flash-1017", Efforts: []string{"high", "low"}, Caps: Caps{Tools: true, JSONSchema: true, JSONMode: true, Reasoning: true}, Params: Params{ReasoningEffort: "high", Temperature: new(1.0), Extra: map[string]any{"top_p": 1.0}}},
	{
		ID: qwenLarge, Efforts: []string{"xhigh", "high", "medium", "low", "none"}, ByEffort: map[string]Params{"none": {Temperature: new(0.7), Extra: map[string]any{"top_p": 0.8, "presence_penalty": 1.5, "chat_template_kwargs": map[string]any{"enable_thinking": false}}}}, Context: 256000, MaxOutput: 32768,
		Caps: Caps{Tools: true, JSONSchema: true, JSONMode: true, Reasoning: true},
		// mittwald reads the depth from chat_template_kwargs (a top-level
		// reasoning_effort is ignored); xhigh, medium or low
		Params: Params{Temperature: new(1.0), ReasoningEffort: "xhigh", EffortInTemplate: true, Extra: map[string]any{
			"top_p": 0.95, "top_k": 20, "min_p": 0.0, "presence_penalty": 0.0, "repetition_penalty": 1.0,
		}},
	},
	{
		ID: qwenFast, Efforts: []string{"none"}, Context: 256000, MaxOutput: 32768,
		Caps: Caps{Tools: true, JSONSchema: true, JSONMode: true},
		Params: Params{Temperature: new(0.7), Extra: map[string]any{
			"top_p": 1.0, "top_k": 40, "min_p": 0.0, "presence_penalty": 2.0, "repetition_penalty": 1.0,
			"chat_template_kwargs": map[string]any{"enable_thinking": false},
		}},
	},
}

// KnownModel returns the settings the kit knows for a model ID.
func KnownModel(id string) (ModelInfo, bool) {
	i := slices.IndexFunc(knownModels, func(m ModelInfo) bool { return m.ID == id })
	if i < 0 {
		return ModelInfo{}, false
	}
	return cloneModel(knownModels[i]), true
}

// Model returns the preset's description of a model, or what the kit knows
// about it.
func (p Preset) Model(id string) (ModelInfo, bool) {
	if i := slices.IndexFunc(p.Models, func(m ModelInfo) bool { return m.ID == id }); i >= 0 {
		return p.Models[i], true
	}
	return KnownModel(id)
}

// LookupPreset finds a preset by name, case-insensitively.
func LookupPreset(name string) (Preset, bool) {
	i := slices.IndexFunc(presets, func(p Preset) bool { return strings.EqualFold(p.Name, name) })
	if i < 0 {
		return Preset{}, false
	}
	return Presets()[i], true
}

// Presets returns independent copies of the built-in compatible endpoints.
func Presets() []Preset {
	out := slices.Clone(presets)
	for i, p := range out {
		out[i].KeyEnv = slices.Clone(p.KeyEnv)
		out[i].Models = slices.Clone(p.Models)
		for j, m := range p.Models {
			out[i].Models[j] = cloneModel(m)
		}
	}
	return out
}

func cloneModel(m ModelInfo) ModelInfo {
	m.Efforts = slices.Clone(m.Efforts)
	m.ByEffort = maps.Clone(m.ByEffort)
	for k, v := range m.ByEffort {
		m.ByEffort[k] = Params{}.With(Tuning{Params: v})
	}
	p := Params{}.With(Tuning{Params: m.Params})
	p.EffortInTemplate = m.Params.EffortInTemplate
	m.Params = p
	return m
}
