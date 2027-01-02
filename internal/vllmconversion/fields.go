package vllmconversion

import (
	"slices"
	"strings"
)

type fieldRule struct {
	group   Group
	note    string
	confirm bool
}

type fieldRules []struct {
	rule   fieldRule
	fields []string
}

func lost(note string) fieldRule { return fieldRule{group: GroupLost, note: note} }
func lostWithConfirm(note string) fieldRule {
	return fieldRule{group: GroupLost, note: note, confirm: true}
}
func unneeded(note string) fieldRule          { return fieldRule{group: GroupUnneeded, note: note} }
func carriedByConverter() fieldRule           { return fieldRule{} }
func (rule fieldRule) handledElsewhere() bool { return rule.group == "" }

const (
	noteOtherLane      = "The new config is for text only. The old config keeps this."
	noteByHand         = "Not set automatically. It can be added by hand in serve_args."
	noteKoboldServer   = "A setting of the KoboldCpp or llama.cpp server. vLLM has no equivalent."
	noteRouterManages  = "The router manages this for vLLM."
	noteAutomatic      = "vLLM does this by itself."
	noteCPUOnly        = "Has no meaning when the whole model is on the GPU."
	noteGPUChoice      = "vLLM does not split a model this way. tensor_parallel_size, or --device-ids in serve_args, can be set by hand."
	noteNoCPUOffload   = "vLLM does not keep parts of a model in normal memory. The whole model has to fit on the GPU."
	noteMediaLimits    = "vLLM has other settings for this, which depend on the model. " + noteByHand
	noteSpeculative    = "Answers stay the same, but can come slower."
	noteModelOverride  = "vLLM cannot change the model like this through the router, so answers can differ."
	noteOtherTemplate  = "The new config uses the chat template of the model, so answers can differ."
	noteLoRA           = "The new config answers without it. vLLM cannot use GGUF adapters."
	noteKVQuantization = "vLLM keeps the KV cache in full precision, which needs more GPU memory."
	noteDecision       = "The router detects this for vLLM models."
	noteReasoning      = "Can often be set through jinja_kwargs, with a name that depends on the model."
	noteRPC            = "vLLM does not use llama.cpp RPC servers."
	noteAlwaysTemplate = "vLLM always uses the chat template."
	noteToolCalls      = "Automatic tool calls do not work yet. Clients that let the model call tools will fail."
	noteOldModelFile   = "Only describes the model file of the old config."
	noteMCP            = "vLLM configs cannot use MCP servers."
)

var conversionRules = fieldRules{
	{carriedByConverter(), []string{
		"backend_mode", "model", "model_param", "contextsize", "jinja_kwargs", "router_jinja_kwargs_precedence",
		"gendefaults", "gendefaultsoverwrite", "mmproj", "router_idle_unload_seconds", "router_unload_policy",
		"gpulayers",
	}},
	{unneeded(noteRouterManages), []string{
		"host", "port", "quiet", "launch", "showgui", "skiplauncher", "routermode", "autoswapmode", "config", "baseconfig",
		"vllm", "downloaddir", "sse_ping_interval", "reqtimeout", "port_param", "singleinstance", "istemplate", "ignoremissing", "foreground",
	}},
	{unneeded(noteAutomatic), []string{
		"multiuser", "parallelrequests", "parallel", "paralleltotalcontext", "cont_batching", "contbatch", "batchsize", "blasbatchsize", "ubatchsize",
		"flashattention", "noflashattention", "kv_unified", "kv_unified_per_slot", "cache_idle_slots", "cache_ram", "ctx_checkpoints",
		"smartcache", "smartcontext", "swa_full", "useswa", "noswa", "swapadding", "pipelineparallel", "nopipelineparallel", "autofit",
		"usecublas", "nommq", "no_op_offload", "noshift", "autofitpadding",
	}},
	{unneeded(noteAlwaysTemplate), []string{"jinja"}},
	{lost(noteToolCalls), []string{"jinja_tools"}},
	{unneeded(noteOldModelFile), []string{"shard", "nomodel"}},
	{unneeded(noteCPUOnly), []string{
		"threads", "blasthreads", "usemmap", "usemlock", "usedirectio", "load_mode", "lazy_mode",
	}},
	{lost(noteNoCPUOffload), []string{
		"usecpu", "lowvram", "moecpu", "ffncpu", "n_cpu_ffn", "moe_cache_mib", "moe_cache_cpu_share", "overridetensors",
	}},
	{lost(noteGPUChoice), []string{"splitmode", "tensor_split", "maingpu", "device", "usecuda", "usevulkan"}},
	{lost(noteKVQuantization), []string{"quantkv", "cache_type_k", "cache_type_v"}},
	{lost(noteSpeculative), []string{
		"draftmodel", "draftamount", "draftgpulayers", "draftgpusplit", "draft_dflash", "draft_dspark", "usemtp",
		"spec_type", "spec_draft_type_k", "spec_draft_type_v", "spec_draft_p_min", "spec_draft_n_ubatch", "spec_draft_sampling",
	}},
	{lostWithConfirm(noteLoRA), []string{"lora", "loramult"}},
	{lostWithConfirm(noteOtherTemplate), []string{"jinjatemplate", "chatcompletionsadapter"}},
	{lostWithConfirm(noteModelOverride), []string{"ropeconfig", "overridenativecontext", "overridekv", "nobostoken", "moeexperts"}},
	{lost(noteReasoning), []string{"jinjathink", "reasoningeffort", "reasoning_effort", "reasoning_preserve"}},
	{lost(noteMediaLimits), []string{
		"mmprojcpu", "mmproj_auto", "mmproj_device", "visionmaxres", "visionmintokens", "visionmaxtokens",
		"video_fps", "video_timestamp_interval", "media_allow_private_urls",
	}},
	{lost(noteDecision), []string{"decision_type", "router_decision_default"}},
	{lost(noteMCP), []string{"mcp_enabled", "mcp_servers", "mcpfile"}},
	{lost(noteRPC), []string{"rpcmode", "rpcport", "rpchost", "rpcdevice", "rpctargets"}},
	{lost(noteKoboldServer), []string{
		"admin", "adminpassword", "admindir", "adminunloadtimeout", "password", "ssl", "nocertify", "remotetunnel", "queuelimit",
		"autoswapthreshold", "multiplayer", "websearch", "maxrequestsize", "onready", "preloadstory", "savedatafile", "defaultgenamt",
		"genlimit", "promptlimit", "ratelimit", "debugmode", "api_key_file", "log_prompts_dir", "tools_runtime", "agent", "agentload", "ui_agent",
		"models_dir", "models_preset", "models_max", "models_autoload",
		"hordemodelname", "hordeworkername", "hordekey", "hordemaxctx", "hordegenlen", "hordeconfig",
	}},
	{lost(noteOtherLane), []string{
		"embeddingsmodel", "embeddingsmaxctx", "embeddingsgpu", "run_embed_separate", "router_run_separate", "pooling",
		"whispermodel", "transcribemodel", "transcribealigner", "ttsmodel", "ttswavtokenizer", "talkermodel", "code2wavmodel",
		"ttsdir", "ttsgpu", "ttsmaxlen", "ttsthreads", "realtime",
		"musicllm", "musicembeddings", "musicdiffusion", "musicvae", "musiclowvram",
		"enableguidance", "sampling_method", "high_noise_sampling_method", "scheduler", "type", "rng", "sampler_rng", "prediction",
		"lora_apply_mode", "cache_mode", "cache_option",
	}},
}

var (
	otherLaneFieldPrefixes = []string{"sd", "whispercpp_"}
	portableFieldSuffixes  = []string{"_filename", "_hash", "_hf"}
)

var ruleByField = conversionRules.byField()

func (rules fieldRules) byField() map[string]fieldRule {
	byField := map[string]fieldRule{}
	for _, entry := range rules {
		for _, field := range entry.fields {
			byField[field] = entry.rule
		}
	}
	return byField
}

func ruleFor(field string) (fieldRule, bool) {
	if rule, known := ruleByField[field]; known {
		return rule, true
	}
	if slices.ContainsFunc(otherLaneFieldPrefixes, func(prefix string) bool { return strings.HasPrefix(field, prefix) }) {
		return lost(noteOtherLane), true
	}
	for _, suffix := range portableFieldSuffixes {
		if base, portable := strings.CutSuffix(field, suffix); portable {
			if _, known := ruleFor(base); known {
				return unneeded("Only describes where the file of " + base + " comes from."), true
			}
		}
	}
	return fieldRule{}, false
}
