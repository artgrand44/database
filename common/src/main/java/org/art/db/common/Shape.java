package org.art.db.common;

import java.util.Objects;

import com.github.davidmoten.geo.GeoHash;

public class Shape implements Comparable<Shape>{
	private final double size;
	private final boolean box;
	private final String geoHash;
	
	public Shape(double latitude, double longitude, double size, boolean box) {
		this.size = size;
		this.box = box;
		this.geoHash = GeoHash.encodeHash(latitude, longitude);
	}

	public double getSize() {
		return size;
	}

	public boolean isBox() {
		return box;
	}

	public String getGeoHash() {
		return geoHash;
	}

	@Override
	public int hashCode() {
		return Objects.hash(geoHash, Boolean.valueOf(box), Double.valueOf(size));
	}

	@Override
	public boolean equals(Object obj) {
		if (this == obj) {
			return true;
		} else if (obj instanceof Shape other) {
			return Objects.equals(geoHash, other.geoHash) && box == other.box && size == other.size;
		} else {
			return false;
		}
	}

	@Override
	public String toString() {
		return "Shape [size=" + size + ", rectangle=" + box + ", hash=" + geoHash + "]";
	}

	@Override
	public int compareTo(Shape that) {
		return this.geoHash.compareTo(that.geoHash);
	}
	
	
}
