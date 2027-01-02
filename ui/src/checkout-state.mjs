// Polling is shared by payment confirmation and independent grant sync.
export function orderDelay(attempt, retryAfter = 0) {
  const seconds = Math.max(retryAfter, Math.min(30, 2 ** Math.min(attempt, 5)));
  return (seconds + Math.random()) * 1000;
}

export async function checkoutRequest(send, request, signal, verifyOrder = false) {
  const { username, target } = request;
  signal.throwIfAborted();
  if (verifyOrder) {
    const current = await send({ action: "list", username });
    signal.throwIfAborted();
    const order = current.orders?.find(item => item.id === target);
    if (!current.alipay_payments || current.paused || current.mock_payments ||
        order?.status !== "pending" || order.pay_channel !== "alipay" ||
        !(current.server_time > 0 && order.expires - current.server_time >= 65)) return current;
  }
  const result = await send(request);
  signal.throwIfAborted();
  return result;
}
