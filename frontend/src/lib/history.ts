/**
 * ブラウザの「戻る / 進む」と同じ履歴。フォルダを開くたびに積み、マウスのサイドボタン(戻る・進む)や
 * Alt+←/→ で行き来する。途中で別のフォルダを開いたら、それより先の「進む」履歴は捨てる。
 */
export class NavHistory<T> {
  private items: T[];
  private index = 0;

  constructor(
    initial: T,
    private readonly limit = 100,
  ) {
    this.items = [initial];
  }

  get current(): T {
    return this.items[this.index];
  }

  get canBack(): boolean {
    return this.index > 0;
  }

  get canForward(): boolean {
    return this.index < this.items.length - 1;
  }

  /** 新しい場所へ移動した。いまと同じ場所なら、何もしない。 */
  push(value: T): void {
    if (Object.is(value, this.current)) return;
    this.items = this.items.slice(0, this.index + 1);
    this.items.push(value);
    if (this.items.length > this.limit) this.items.shift();
    this.index = this.items.length - 1;
  }

  /** 1つ戻る。戻れなければ undefined。 */
  back(): T | undefined {
    if (!this.canBack) return undefined;
    this.index--;
    return this.current;
  }

  /** 1つ進む。進めなければ undefined。 */
  forward(): T | undefined {
    if (!this.canForward) return undefined;
    this.index++;
    return this.current;
  }
}
