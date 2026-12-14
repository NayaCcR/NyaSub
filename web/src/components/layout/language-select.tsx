import { Languages } from "lucide-react";
import { SelectMenu } from "@nayaccr/ui";
import { useI18n } from "@/components/providers/locale-provider";

const LABELS: Record<string, string> = {
  "zh-CN": "简体中文",
  "en-US": "English",
};

export function LanguageSelect() {
  const { locale, locales, setLocale } = useI18n();

  return (
    <SelectMenu
      ariaLabel="切换界面语言"
      value={locale}
      onValueChange={setLocale}
      align="end"
      size="sm"
      prefix={<Languages className="h-3.5 w-3.5" />}
      options={locales.map((code) => ({
        value: code,
        label: LABELS[code] ?? code,
      }))}
    />
  );
}
