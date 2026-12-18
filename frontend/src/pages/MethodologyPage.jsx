import React from "react";

const FLOW_STEPS = [
  {
    title: "Сбор рыночных данных",
    text:
      "Воркер регулярно забирает спотовые пары с CEX, сохраняет минутные свечи и считает признаки: доходность, объем, волатильность и ликвидность.",
  },
  {
    title: "Поиск аномалии",
    text:
      "Для каждой пары текущее значение сравнивается с историческим базовым уровнем. Система ищет движение цены, скачок объема и скачок волатильности.",
  },
  {
    title: "Объединение сигналов",
    text:
      "Если по одному токену подряд пришло несколько типов аномалий, они объединяются в один эпизод. Так одна рыночная ситуация не раздувает таблицу.",
  },
  {
    title: "Onchain-анализ",
    text:
      "Для контрактных токенов система ищет крупные переводы и активность топ-холдеров в Ethereum, BNB Chain, Solana и HyperEVM.",
  },
  {
    title: "Оценка и вывод",
    text:
      "Итоговая строка получает 100-балльную оценку, критичность, confidence score, краткое объяснение и ссылку на транзакцию в блокчейн-сканере.",
  },
];

const SCORE_RULES = [
  { range: "0-39", label: "Низкая", text: "Слабый или одиночный рыночный сигнал без убедительного подтверждения." },
  { range: "40-64", label: "Средняя", text: "Аномалия заметна, но часть факторов слабая или onchain-данные не подтверждают движение." },
  { range: "65-84", label: "Высокая", text: "Сильный рыночный импульс, несколько компонентов или заметное движение крупного кошелька." },
  { range: "85-100", label: "Критическая", text: "Редкий сильный эпизод с несколькими подтверждениями и/или значимым onchain-участником." },
];

const ONCHAIN_STATUSES = [
  {
    name: "Кошелек купил / продал",
    text: "Найден крупный входящий или исходящий перевод токена от адреса из топа или значимого кошелька.",
  },
  {
    name: "Крупный перевод",
    text: "Найдено движение, которое может объяснять импульс, но оно не всегда является прямой покупкой или продажей на CEX.",
  },
  {
    name: "Не контрактный токен",
    text: "Пара относится к нативной монете или активу без подходящего ERC-20/BEP-20/SPL-контракта для анализа холдеров.",
  },
  {
    name: "Контракт не найден",
    text: "Система не смогла надежно сопоставить тикер с контрактом в поддерживаемых сетях.",
  },
  {
    name: "Лимит API",
    text: "Сканер или RPC временно ограничил запросы. Сигнал остается рыночным, но onchain-подтверждение не добавляется.",
  },
];

const CONFIDENCE_FACTORS = [
  "Сила рыночного отклонения относительно исторической базы.",
  "Количество одновременно сработавших компонентов: цена, объем, волатильность.",
  "Повторение сигнала на нескольких биржах или рядом расположенных минутах.",
  "Наличие крупного onchain-движения и понятной маркировки кошелька.",
  "Качество сопоставления токена с контрактом и отсутствие ошибок API.",
];

function MethodologyPage() {
  return (
    <div className="stack methodology-page">
      <section className="card methodology-hero">
        <p className="eyebrow">Методика анализа</p>
        <h2>Как система находит и объясняет аномалии</h2>
        <p className="settings-intro">
          Проект соединяет рыночные данные с CEX и onchain-активность крупных кошельков. Цель не просто показать
          скачок цены или объема, а объяснить, мог ли конкретный крупный держатель участвовать в движении.
        </p>
      </section>

      <section className="card">
        <h2>Пайплайн</h2>
        <div className="methodology-flow">
          {FLOW_STEPS.map((step, index) => (
            <article className="methodology-step" key={step.title}>
              <span className="methodology-step-index">{String(index + 1).padStart(2, "0")}</span>
              <div>
                <h3>{step.title}</h3>
                <p>{step.text}</p>
              </div>
            </article>
          ))}
        </div>
      </section>

      <section className="grid grid-2">
        <article className="card">
          <h2>Оценка 0-100</h2>
          <p className="settings-intro">
            Балл показывает силу события. Сначала считается рыночная часть, затем добавляется ограниченный вклад
            onchain-фактора: крупный кошелек, размер перевода, направление и качество источника.
          </p>
          <div className="methodology-table-wrap">
            <table className="methodology-table">
              <thead>
                <tr>
                  <th>Диапазон</th>
                  <th>Критичность</th>
                  <th>Смысл</th>
                </tr>
              </thead>
              <tbody>
                {SCORE_RULES.map((rule) => (
                  <tr key={rule.range}>
                    <td>{rule.range}</td>
                    <td>{rule.label}</td>
                    <td>{rule.text}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </article>

        <article className="card">
          <h2>Confidence score</h2>
          <p className="settings-intro">
            Confidence отделен от оценки. Он отвечает на вопрос: насколько системе можно доверять в интерпретации
            сигнала, а не насколько сильным был сам импульс.
          </p>
          <div className="settings-glossary">
            {CONFIDENCE_FACTORS.map((factor) => (
              <p key={factor}>{factor}</p>
            ))}
          </div>
        </article>
      </section>

      <section className="card">
        <h2>Onchain-статусы</h2>
        <p className="settings-intro">
          Колонка «Холдер» показывает лучший найденный результат по токену. Если транзакция найдена, запись ведет
          на соответствующий сканер: Etherscan, BscScan, Solscan или Hypurrscan.
        </p>
        <div className="grid grid-2 methodology-status-grid">
          {ONCHAIN_STATUSES.map((status) => (
            <article className="methodology-status" key={status.name}>
              <strong>{status.name}</strong>
              <p>{status.text}</p>
            </article>
          ))}
        </div>
      </section>

      <section className="card">
        <h2>Ограничения</h2>
        <div className="settings-glossary">
          <p>
            <strong>Wrapped-токены</strong>: CEX-пара может относиться к активу из другой сети, а onchain-анализ
            использует доступный контракт в поддерживаемой сети.
          </p>
          <p>
            <strong>API-лимиты</strong>: публичные сканеры ограничивают частоту запросов, поэтому часть сигналов может
            временно оставаться без onchain-подтверждения.
          </p>
          <p>
            <strong>Интерпретация</strong>: крупный перевод не всегда означает покупку или продажу на бирже. Поэтому
            система показывает объяснение и confidence, а не только итоговый балл.
          </p>
          <p>
            <strong>Назначение</strong>: результат является аналитическим сигналом для исследования, а не торговой
            рекомендацией.
          </p>
        </div>
      </section>
    </div>
  );
}

export default MethodologyPage;
