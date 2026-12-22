import { createProxyClient } from "../index.mjs"

function request(apiKey, payload, signal) {
  if (typeof apiKey !== "string" || !apiKey || /[\r\n]/.test(apiKey)) {
    throw new TypeError("Invalid API key")
  }
  return {
    method: "POST",
    headers: {
      authorization: "Bearer " + apiKey,
      "content-type": "application/json"
    },
    body: JSON.stringify(payload),
    signal
  }
}

export async function sendJSON(networkSettings, apiKey, payload, signal) {
  const network = await createProxyClient(networkSettings)
  try {
    return await network.json(request(apiKey, payload, signal))
  } finally {
    await network.close()
  }
}

export async function* streamEvents(networkSettings, apiKey, payload, signal) {
  const network = await createProxyClient(networkSettings)
  try {
    for await (const event of network.events(request(apiKey, payload, signal))) {
      if (event.data === "[DONE]") break
      yield event
    }
  } finally {
    await network.close()
  }
}
