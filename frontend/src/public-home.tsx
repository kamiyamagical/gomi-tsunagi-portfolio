export function PublicHome() {
  return (
    <>
      <header className="brand">
        <div className="container">
          <span className="brand-mark" aria-hidden="true">
            つ
          </span>
          <a className="brand-link" href="/">
            ごみつなぎ
          </a>
          <a className="home-login" href="/login">
            ログイン
          </a>
        </div>
      </header>
      <main className="container public-home">
        <section className="home-hero" aria-labelledby="home-title">
          <p className="eyebrow">ごみ出し支援サービス</p>
          <h1 id="home-title">
            ごみ出しの支援を、
            <br />
            人と人でつないでいく。
          </h1>
          <p className="home-lead">
            ひとりでのごみ出しが難しい方のために。
            <br />
            窓口・収集担当者・家族や関係者が、支援の予定と結果を共有します。
          </p>
          <p className="home-assurance">
            支援を受けるご本人のスマートフォンやアカウントは必要ありません。
          </p>
          <div className="home-actions">
            <a className="home-button" href="/login">
              利用者ログイン
            </a>
            <a href="#how-it-works">支援の流れを見る ↓</a>
          </div>
        </section>
        <section className="home-section" aria-labelledby="roles-title">
          <h2 id="roles-title">それぞれの立場から、支援をつなぐ</h2>
          <div className="cards">
            <article className="card">
              <p className="eyebrow">窓口</p>
              <h3>予定と相談をまとめる</h3>
              <p>
                本人と合意した支援計画を確認し、休止の相談や、対応が必要な報告を受け付けます。
              </p>
            </article>
            <article className="card">
              <p className="eyebrow">収集担当者</p>
              <h3>担当の訪問を確認する</h3>
              <p>
                訪問日と合意した置き場所を確認し、ごみの収集結果を記録します。
              </p>
            </article>
            <article className="card">
              <p className="eyebrow">家族・関係者</p>
              <h3>予定と結果を見守る</h3>
              <p>
                閲覧を許可された世帯の、次回の予定・休止日・最近の結果を確認できます。
              </p>
            </article>
          </div>
        </section>
        <section
          className="home-section"
          id="how-it-works"
          aria-labelledby="flow-title"
        >
          <h2 id="flow-title">支援の流れ</h2>
          <ol className="home-steps">
            <li>
              <h3>窓口と相談する</h3>
              <p>支援の曜日やごみの置き場所、連絡方法を相談して決めます。</p>
            </li>
            <li>
              <h3>合意した場所から収集する</h3>
              <p>収集担当者が予定を確認して訪問し、結果を記録します。</p>
            </li>
            <li>
              <h3>結果を共有し、必要な対応へ</h3>
              <p>
                窓口と許可された家族・関係者が結果を確認。対応が必要なときは窓口が確認を進めます。
              </p>
            </li>
          </ol>
        </section>
        <aside className="notice">
          <h2>支援の相談・お休みの連絡について</h2>
          <p>
            支援を受けている方は、事前に案内された窓口へご連絡ください。ご本人への連絡は、合意した方法で行います。
          </p>
        </aside>
        <footer>ごみつなぎ · 支援の予定と結果をつなぐ</footer>
      </main>
    </>
  );
}
