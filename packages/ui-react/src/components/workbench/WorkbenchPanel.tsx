// Progressive Engineering Workbench Container — Radix Tabs
import { useTranslation } from "react-i18next";
import { FileCode2, FileDiff, Radio, ShieldAlert, X } from "lucide-react";
import type { WorkbenchTab } from "@solir/stave";
import { useI18n } from "../../i18n";
import { useDispatch, useSlice } from "../../primitives/StaveContext";
import { Badge } from "../ui/badge";
import { Button } from "../ui/button";
import { Separator } from "../ui/primitives";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../ui/tabs";
import {
  WorkbenchApprovalsTab,
  WorkbenchDiffTab,
  WorkbenchFilesTab,
  WorkbenchP2PTab,
} from "./WorkbenchTabs";

export function WorkbenchPanel({ onClose }: { onClose: () => void }) {
  const dispatch = useDispatch();
  const { t } = useI18n();
  const { t: tNat } = useTranslation(["web", "native"]);
  const workbenchTab = useSlice((s) => s.workbenchTab);

  return (
    <div className="flex h-full w-full min-w-0 flex-col overflow-hidden">
      <div className="flex items-center justify-between px-3.5 py-2.5">
        <div className="flex items-center gap-2">
          <span className="font-sans text-sm font-semibold text-foreground">
            {t("workbench.title")}
          </span>
          <Badge variant="outline">{t("workbench.local")}</Badge>
        </div>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={tNat("native:workbench.closeAria")}
          onClick={onClose}
        >
          <X className="size-3.5" />
        </Button>
      </div>

      <Separator />

      <Tabs
        value={workbenchTab}
        onValueChange={(value) => {
          if (value === "files" || value === "diff" || value === "tasks" || value === "p2p") {
            void dispatch({ kind: "ui.setWorkbenchTab", tab: value as WorkbenchTab });
          }
        }}
        className="flex min-h-0 flex-1 flex-col overflow-hidden p-3"
      >
        <TabsList className="grid w-full grid-cols-4">
          <TabsTrigger value="diff">
            <FileDiff className="size-3" />
            <span>{tNat("native:workbench.tabDiff")}</span>
          </TabsTrigger>
          <TabsTrigger value="files">
            <FileCode2 className="size-3" />
            <span>{tNat("native:workbench.tabFiles")}</span>
          </TabsTrigger>
          <TabsTrigger value="tasks">
            <ShieldAlert className="size-3" />
            <span>{tNat("native:workbench.tabApprovals")}</span>
          </TabsTrigger>
          <TabsTrigger value="p2p">
            <Radio className="size-3" />
            <span>{tNat("native:workbench.tabP2p")}</span>
          </TabsTrigger>
        </TabsList>

        <TabsContent value="diff" className="min-h-0 flex-1 overflow-hidden">
          <WorkbenchDiffTab />
        </TabsContent>
        <TabsContent value="files" className="min-h-0 flex-1 overflow-hidden">
          <WorkbenchFilesTab />
        </TabsContent>
        <TabsContent value="tasks" className="min-h-0 flex-1 overflow-hidden">
          <WorkbenchApprovalsTab />
        </TabsContent>
        <TabsContent value="p2p" className="min-h-0 flex-1 overflow-hidden">
          <WorkbenchP2PTab />
        </TabsContent>
      </Tabs>
    </div>
  );
}
