// 使用系统字体绘制中文，生成离线可打印的 A4 页面。不解析来自笔记的 HTML。
export async function saveStudyPdf(title: string, text: string) {
  const { PDFDocument, PageSizes } = await import("pdf-lib");
  const pdf = await PDFDocument.create();
  pdf.setTitle(title);
  const canvas = document.createElement("canvas");
  canvas.width = 1240;
  canvas.height = 1754;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw Error("当前设备无法绘制 PDF");
  let y = 0;
  function start() {
    ctx!.fillStyle = "white";
    ctx!.fillRect(0, 0, 1240, 1754);
    ctx!.fillStyle = "#846638";
    ctx!.font = "bold 23px sans-serif";
    ctx!.fillText("细品得到    /    学习资料", 96, 90);
    ctx!.fillText(String(pdf.getPageCount() + 1).padStart(2, "0"), 1090, 1666);
    ctx!.fillStyle = "#dfd9ce";
    ctx!.fillRect(96, 114, 1048, 2);
    y = 189;
  }
  async function finish() {
    const img = await pdf.embedJpg(canvas.toDataURL("image/jpeg", 0.94));
    const page = pdf.addPage(PageSizes.A4);
    page.drawImage(img, {
      x: 0,
      y: 0,
      width: page.getWidth(),
      height: page.getHeight(),
    });
  }
  start();
  for (const [idx, para] of [title, ...text.split(/\r?\n/)].entries()) {
    const heading = idx === 0 || /^#{1,4} /.test(para);
    const size = idx === 0 ? 46 : heading ? 34 : 29;
    ctx.font = (heading ? "bold " : "") + size + "px sans-serif";
    let line = "",
      width = 0;
    const flush = async () => {
      if (y > (heading ? 1510 : 1604)) {
        await finish();
        start();
        ctx.font = (heading ? "bold " : "") + size + "px sans-serif";
      }
      ctx.fillStyle = "#29261f";
      ctx.fillText(line, 96, y, 1048);
      y += size * 1.65;
      line = "";
      width = 0;
    };
    for (const c of para.replace(/^#{1,4} /, "")) {
      const w = ctx.measureText(c).width;
      if (width + w > 1048) await flush();
      line += c;
      width += w;
    }
    if (line) await flush();
    y += heading ? 22 : 10;
  }
  await finish();
  const save = window.go?.main?.App?.SaveStudyPDF;
  if (save) return save(await pdf.saveAsBase64());
  const url = URL.createObjectURL(
    new Blob([new Uint8Array(await pdf.save())], { type: "application/pdf" }),
  );
  const a = document.createElement("a");
  a.href = url;
  a.download = title.replace(/[\\/:*?"<>|]/g, "_").slice(0, 64) + ".pdf";
  a.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 30000);
  return true;
}
