"use client";

import { useState } from "react";
import { ProfileCard } from "@/components/profile-card";
import { FileUploader } from "@/components/file-uploader";
import { FileList } from "@/components/file-list";

export default function Home() {
  const [refreshSignal, setRefreshSignal] = useState(0);

  return (
    <div className="flex flex-col flex-1 items-center justify-center bg-muted font-sans">
      <main className="flex flex-1 w-full max-w-3xl flex-col items-center gap-10 bg-background py-32 px-16 sm:items-start">
        <ProfileCard />

        <div className="flex flex-col gap-2 sm:items-start">
          <h2 className="text-lg font-semibold text-foreground">
            Upload files
          </h2>
          <FileUploader onUploaded={() => setRefreshSignal((v) => v + 1)} />
        </div>

        <div className="flex flex-col gap-2 sm:items-start">
          <h2 className="text-lg font-semibold text-foreground">Your files</h2>
          <FileList refreshSignal={refreshSignal} />
        </div>
      </main>
    </div>
  );
}
