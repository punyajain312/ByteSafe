import { useEffect, useState } from "react";
import { listPublicFiles } from "../api/public";
import toast from "react-hot-toast";
import PublicFileList, { type PublicFile } from "../components/PublicFileList";

const API_URL = import.meta.env.VITE_API_BASE_URL;

if (!API_URL) {
  throw new Error("VITE_API_BASE_URL is not defined");
}

export default function PublicFilesPage() {
  const [files, setFiles] = useState<PublicFile[]>([]);
  const [loading, setLoading] = useState(true);

  const load = async () => {
    try {
      setLoading(true);
      const res = await listPublicFiles();
      setFiles(res.data.files || []);
    } catch (err) {
      toast.error("Failed to load public files");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  const handleDownloadClick = (shareId: string) => {
    // Public files need no login, so the browser can fetch the file directly.
    // The server counts the download as part of this one request.
    window.open(`${API_URL}/public/download?id=${shareId}`, "_blank");
    setTimeout(load, 1500); // refresh the download counter
  };

  if (loading) {
    return <p className="text-gray-500 text-center mt-10">Loading public files...</p>;
  }

  return (
    <div className="min-h-screen bg-gray-100 p-6">
      <div className="max-w-5xl mx-auto bg-white p-6 rounded shadow">
        <h1 className="text-2xl font-bold mb-6">Publicly Shared Files</h1>
        <PublicFileList files={files} onDownload={handleDownloadClick} />
      </div>
    </div>
  );
}