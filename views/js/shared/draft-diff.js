// diffDraftProposal 比對兩段草稿文字：前後相同的部分原樣，中間以最長共同子序列標出新增與刪除；兩段合計超過 4000 字不比對（overLimit）。
function diffDraftProposal(oldStr, newStr) {
  if (oldStr.length + newStr.length > 4000) {
    return { overLimit: true, tokens: [{ type: 'same', text: newStr }] };
  }

  let p = 0;
  while (p < oldStr.length && p < newStr.length && oldStr[p] === newStr[p]) {
    p++;
  }

  let s = 0;
  while (
    s < (oldStr.length - p) &&
    s < (newStr.length - p) &&
    oldStr[oldStr.length - 1 - s] === newStr[newStr.length - 1 - s]
  ) {
    s++;
  }

  const prefix = newStr.slice(0, p);
  const suffix = s > 0 ? newStr.slice(newStr.length - s) : '';
  const midOld = oldStr.slice(p, oldStr.length - s);
  const midNew = newStr.slice(p, newStr.length - s);

  const tokens = [];
  if (prefix) tokens.push({ type: 'same', text: prefix });

  if (midNew.length > 0) {
    if (midOld.length === 0) {
      tokens.push({ type: 'added', text: midNew });
    } else {
      const M = midOld.length;
      const N = midNew.length;
      const dp = Array.from({ length: M + 1 }, () => new Uint16Array(N + 1));
      for (let i = 1; i <= M; i++) {
        const ca = midOld.charCodeAt(i - 1);
        for (let j = 1; j <= N; j++) {
          if (ca === midNew.charCodeAt(j - 1)) {
            dp[i][j] = dp[i - 1][j - 1] + 1;
          } else {
            dp[i][j] = Math.max(dp[i - 1][j], dp[i][j - 1]);
          }
        }
      }

      const matchedInB = new Uint8Array(N);
      let i = M;
      let j = N;
      while (i > 0 && j > 0) {
        if (midOld.charCodeAt(i - 1) === midNew.charCodeAt(j - 1) && dp[i][j] === dp[i - 1][j - 1] + 1) {
          matchedInB[j - 1] = 1;
          i--;
          j--;
        } else if (dp[i - 1][j] >= dp[i][j - 1]) {
          i--;
        } else {
          j--;
        }
      }

      let curType = matchedInB[0] ? 'same' : 'added';
      let curStart = 0;
      for (let k = 1; k < N; k++) {
        const type = matchedInB[k] ? 'same' : 'added';
        if (type !== curType) {
          tokens.push({ type: curType, text: midNew.slice(curStart, k) });
          curType = type;
          curStart = k;
        }
      }
      tokens.push({ type: curType, text: midNew.slice(curStart) });
    }
  }

  if (suffix) tokens.push({ type: 'same', text: suffix });

  return { overLimit: false, tokens };
}
