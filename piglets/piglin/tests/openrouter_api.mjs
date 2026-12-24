// A mock of OpenRouter's own API for e2e tests, for startMockProvider's get. No request leaves the machine.
export const model = 'acme/large';

const endpoint = (name, tag, prompt, completion, more = {}) => ({
  provider_name: name, tag, model_id: model, context_length: 131072, max_completion_tokens: 16384, quantization: 'fp8',
  pricing: { prompt, completion, input_cache_read: '0.00000005' }, supported_parameters: ['tools'], status: 0,
  uptime_last_30m: 99.6, latency_last_30m: { p50: 640 }, throughput_last_30m: { p50: 82 }, ...more,
});

const endpoints = [
  endpoint('DeepInfra', 'deepinfra/fp4', '0.00000026', '0.00000038', { quantization: 'fp4' }),
  endpoint('Novita', 'novita', '0.00000027', '0.0000004', { uptime_last_30m: 88 }),
  endpoint('Fireworks', 'fireworks', '0.00000056', '0.00000168'),
  endpoint('Google', 'google-vertex/global', '0.0000006', '0.0000017', { context_length: 1048576 }),
  endpoint('SiliconFlow', 'siliconflow', '0.00000027', '0.00000041', { uptime_last_30m: 61 }),
  endpoint('Parasail', 'parasail', '0.0000003', '0.0000005', { supported_parameters: [] }),
  endpoint('Fireworks', 'fireworks/fast', '0.00000112', '0.00000336', { service_tier: 'priority' }),
];

const providers = [
  ['DeepInfra', 'deepinfra', 'US'], ['Novita', 'novita', 'US'], ['Fireworks', 'fireworks', 'US'],
  ['Google Vertex', 'google-vertex', 'US'], ['SiliconFlow', 'siliconflow', 'SG'], ['Parasail', 'parasail', 'US'],
].map(([name, slug, headquarters]) => ({ name, slug, headquarters, datacenters: null }));

const key = {
  label: 'sk-or-v1-0e6...1c9', limit: null, limit_remaining: null, limit_reset: null, usage: 21.4, usage_daily: 0.42,
  usage_weekly: 3.1, usage_monthly: 11.87, byok_usage_monthly: 0, is_free_tier: false, expires_at: null,
  effective_budget: null, free_model_daily_requests: { limit: 1000, used: 12, remaining: 988 },
  data_policy: {
    free_model_training_disabled: true, paid_model_training_disabled: true,
    zdr_required: { anthropic: false, google: false, openai: false, xai: false, other: false },
  },
  allowed_data_regions: ['global'],
};

// get answers what the extension reads. credits is the balance bought, of which 21.40 is spent.
export const openRouter = ({ credits = 25 } = {}) => (path) => {
  switch (path) {
    case `/models/${model}/endpoints`: return { id: model, endpoints };
    case '/endpoints/zdr': return [endpoints[2], endpoints[3], { ...endpoints[1], safety_retention: true }];
    case `/model/${model}`: return { is_open_weight: false };
    case '/providers': return providers;
    case '/key': return key;
    case '/credits': return { total_credits: credits, total_usage: 21.4 };
    case '/generation?id=chatcmpl-mock': return {
      model, provider_name: 'Novita', total_cost: 0.0021, latency: 720, is_byok: false,
      provider_responses: [{ provider_name: 'DeepInfra', status: 429 }, { provider_name: 'Novita', status: 200 }],
    };
    default: return undefined;
  }
};
