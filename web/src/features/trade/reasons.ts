// What the engine's reasons mean, and what the user can do about them.
const REASONS: Record<string, string> = {
  insufficient_margin: "You don't have enough available balance. Deposit more or choose a smaller quantity.",
  price_band: 'The price is more than 1% worse than the mark price. Choose a price closer to it.',
  price_too_far: 'The price is more than 50% away from the mark price. Choose a price closer to it.',
  too_many_orders: 'You already have 100 open orders in this market. Cancel some of them first.',
  reduce_only: 'A reduce-only order can only make your position smaller, and there was nothing (left) to reduce.',
  no_liquidity: 'Nobody offered a price within 1% of the mark price. Try again later or place a limit order.',
  self_trade: 'The rest was cancelled, because it would have met your own order.',
  take_profit: 'Your take-profit closed the position.',
  stop_loss: 'Your stop-loss closed the position.',
  invalid_trigger: 'The take-profit or stop-loss was on the wrong side of the price. The price may have moved in between.',
  liquidation: 'Your position was liquidated.',
  liquidation_in_progress: 'Your position in this market is being liquidated. Wait until that is done.',
  cancelled_by_user: 'You cancelled this order.',
  invalid_quantity: 'The quantity is too small or too large for this market.',
  invalid_price: 'This price is not valid in this market.',
}

export const explainReason = (reason: string) => REASONS[reason] ?? 'The exchange refused this order.'
