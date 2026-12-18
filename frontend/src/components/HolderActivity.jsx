import React from "react";

import { formatHolderSummary, formatHolderTooltip, getHolderAnalysis, getHolderTransactionUrl } from "../utils/onchain";

function HolderActivity({ item, onOpenWallet }) {
  const summary = formatHolderSummary(item);
  const tooltip = formatHolderTooltip(item);
  const url = getHolderTransactionUrl(item);
  const analysis = getHolderAnalysis(item);
  const canOpenWallet = Boolean(
    onOpenWallet
      && analysis?.status === "found"
      && analysis.token_chain
      && analysis.holder_address,
  );
  const openWallet = (event) => {
    event.stopPropagation();
    onOpenWallet({
      chain: analysis.token_chain,
      address: analysis.holder_address,
      label: analysis.holder_label || analysis.holder_short || analysis.holder_address,
    });
  };

  const summaryNode = url ? (
    <a
      className="holder-link"
      href={url}
      target="_blank"
      rel="noreferrer"
      title={tooltip}
      onClick={(event) => event.stopPropagation()}
    >
      {summary}
    </a>
  ) : (
    <span title={tooltip}>{summary}</span>
  );

  if (!canOpenWallet) {
    return summaryNode;
  }

  return (
    <span className="holder-activity">
      {summaryNode}
      <button className="text-link-button holder-profile-link" type="button" onClick={openWallet}>
        профиль
      </button>
    </span>
  );
}

export default HolderActivity;
