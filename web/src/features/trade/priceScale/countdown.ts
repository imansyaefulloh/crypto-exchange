import type { ISeriesApi, ISeriesPrimitive, ISeriesPrimitiveAxisView, SeriesAttachedParameter, SeriesType, Time } from 'lightweight-charts'
import { endOf, type Interval } from '../intervals'
import { remaining } from './scale'

/** A label below the last price, with the time until the candle ends. */
export class Countdown implements ISeriesPrimitive {
  private timer: ReturnType<typeof setInterval> | undefined
  private readonly views: ISeriesPrimitiveAxisView[]

  constructor(series: ISeriesApi<SeriesType>, interval: Interval, lastPrice: () => number) {
    this.views = [
      {
        // Labels at almost the same place move apart, so one pixel is enough to be the lower one.
        coordinate: () => (series.priceToCoordinate(lastPrice()) ?? -100) + 1,
        text: () => remaining(endOf(interval, Date.now()) - Date.now()),
        textColor: () => '#f1f5f9',
        backColor: () => '#475569',
        tickVisible: () => false,
      },
    ]
  }

  attached({ requestUpdate }: SeriesAttachedParameter<Time>) {
    this.timer = setInterval(requestUpdate, 1000)
  }

  detached() {
    clearInterval(this.timer)
  }

  priceAxisViews() {
    return this.views
  }
}
